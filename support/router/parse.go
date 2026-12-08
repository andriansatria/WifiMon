package router

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	quotedArg = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	hexEscape = regexp.MustCompile(`\\x([0-9a-fA-F]{2})`)
	slotIndex = regexp.MustCompile(`WLANConfiguration\.(\d+)`)
)

// constructorCalls returns the string arguments of every `new Name(...)` call in a modem page...
func constructorCalls(src, name string) [][]string {
	var calls [][]string
	marker := "new " + name + "("

	for rest := src; ; {
		i := strings.Index(rest, marker)
		if i < 0 {
			return calls
		}
		rest = rest[i+len(marker):]

		end := callEnd(rest)
		if end < 0 {
			return calls
		}

		var args []string
		for _, m := range quotedArg.FindAllStringSubmatch(rest[:end], -1) {
			args = append(args, unescapeJS(m[1]))
		}
		calls = append(calls, args)
		rest = rest[end:]
	}
}

// callEnd finds the closing parenthesis while skipping parentheses inside quoted strings.
func callEnd(s string) int {
	inString := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && inString:
			i++
		case c == '"':
			inString = !inString
		case c == ')' && !inString:
			return i
		}
	}

	return -1
}

func unescapeJS(s string) string {
	s = hexEscape.ReplaceAllStringFunc(s, func(m string) string {
		b, err := strconv.ParseUint(m[2:], 16, 8)
		if err != nil {
			return m
		}
		return string(rune(b))
	})

	return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(s)
}

func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func slotOf(domain string) int {
	m := slotIndex.FindStringSubmatch(domain)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func atou(s string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return n
}

// NormalizeMAC lowercases a MAC and uses colons as separators.
func NormalizeMAC(mac string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
}

func parseDevices(body string) []Device {
	var devices []Device
	for _, a := range constructorCalls(body, "USERDevice") {
		mac := NormalizeMAC(arg(a, 2))
		if mac == "" {
			continue
		}
		devices = append(devices, Device{
			IP:       arg(a, 1),
			MAC:      mac,
			Port:     arg(a, 3),
			IPType:   arg(a, 4),
			DevType:  arg(a, 5),
			Online:   strings.EqualFold(arg(a, 6), "Online"),
			Duration: arg(a, 8),
			HostName: arg(a, 9),
		})
	}

	return devices
}

func parseStations(body string) []Station {
	var stations []Station
	for _, a := range constructorCalls(body, "stAssociatedDevice") {
		mac := NormalizeMAC(arg(a, 1))
		if mac == "" {
			continue
		}
		stations = append(stations, Station{
			Slot:   slotOf(arg(a, 0)),
			MAC:    mac,
			Uptime: int64(atou(arg(a, 2))),
			RxRate: atoi(arg(a, 3)),
			TxRate: atoi(arg(a, 4)),
			RSSI:   atoi(arg(a, 5)),
			IP:     arg(a, 13),
			Name:   arg(a, 14),
		})
	}

	return stations
}

// parseSSIDs reads WlanBasic.asp, whose stWlan arguments start with domain, name, enable, ssid...
func parseSSIDs(body string) []SSID {
	var ssids []SSID
	for _, a := range constructorCalls(body, "stWlan") {
		slot := slotOf(arg(a, 0))
		if slot == 0 {
			continue
		}
		ssids = append(ssids, SSID{Slot: slot, Enabled: arg(a, 2) == "1", Name: arg(a, 3)})
	}

	return ssids
}

func parseWANCounter(body string) (Counter, bool) {
	calls := constructorCalls(body, "WaninfoStats")
	if len(calls) == 0 {
		return Counter{}, false
	}
	a := calls[0]

	return Counter{
		Source: "wan",
		Up:     atou(arg(a, 11))<<32 + atou(arg(a, 12)),
		Down:   atou(arg(a, 13))<<32 + atou(arg(a, 14)),
	}, true
}

func parseSSIDCounters(body string) []Counter {
	var counters []Counter
	for _, a := range constructorCalls(body, "stPacketInfo") {
		slot := slotOf(arg(a, 0))
		if slot == 0 {
			continue
		}
		counters = append(counters, Counter{
			Source: "ssid" + strconv.Itoa(slot),
			Down:   atou(arg(a, 1)),
			Up:     atou(arg(a, 3)),
			Wrap32: true,
		})
	}

	return counters
}

var (
	filterEnabled = regexp.MustCompile(`enableFilter\s*=\s*'(\d)'`)
	filterMode    = regexp.MustCompile(`\bMode\s*=\s*'(\d)'`)
	pageToken     = regexp.MustCompile(`id="hwonttoken"\s+value="([0-9a-fA-F]+)"`)
)

func parseBlockList(body string) BlockList {
	list := BlockList{
		Enabled:   firstGroup(filterEnabled, body) == "1",
		Blacklist: firstGroup(filterMode, body) == "0",
	}
	for _, a := range constructorCalls(body, "stMacFilter") {
		list.Entries = append(list.Entries, BlockEntry{
			Domain:   arg(a, 0),
			SSIDName: arg(a, 1),
			Name:     arg(a, 2),
			MAC:      NormalizeMAC(arg(a, 3)),
		})
	}

	return list
}

func firstGroup(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

// isBusyLogin recognizes the modem's "too many users / already logged in" answer (s1321)...
func isBusyLogin(body string) bool {
	return strings.Contains(body, "1321") || strings.Contains(strings.ToLower(body), "already logged in")
}
