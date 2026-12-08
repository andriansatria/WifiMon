package router

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Huawei drives an HG8145X6-class ONT over its web UI. The UI is served with TLS on port 80
// and a self-signed certificate, and it keeps the session in a cookie literally named "Cookie"...
type Huawei struct {
	BaseURL  string
	User     string
	Password string
	// SSIDSlots are the WLANConfiguration slots to block MACs on, e.g. 1, 2, 5.
	SSIDSlots []int

	client *http.Client
	mu     sync.Mutex
	cookie string
}

const guestCookie = "Cookie=body:Language:english:id=-1"

var sessionCookie = regexp.MustCompile(`Cookie=(sid=[^;]+)`)

// NewHuawei returns a driver for the Huawei HG8145X6 web admin at baseURL;
// slots are the SSID slots that receive a MAC filter entry on Block.
func NewHuawei(baseURL, user, password string, slots []int) *Huawei {
	return &Huawei{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		User:      user,
		Password:  password,
		SSIDSlots: slots,
		client: &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				// The modem only offers a self-signed certificate on the LAN...
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (h *Huawei) Login(ctx context.Context) error {
	if h.User == "" || h.Password == "" {
		return fmt.Errorf("%w: ROUTER_USER / ROUTER_PASS not set", ErrLogin)
	}

	h.setCookie(guestCookie)
	token, err := h.post(ctx, "/asp/GetRandCount.asp", "")
	if err != nil {
		return fmt.Errorf("router: login token: %w", err)
	}

	form := url.Values{
		"UserName":     {h.User},
		"PassWord":     {base64.StdEncoding.EncodeToString([]byte(h.Password))},
		"Language":     {"english"},
		"x.X_HW_Token": {strings.TrimSpace(token)},
	}
	body, err := h.post(ctx, "/login.cgi", form.Encode())
	if err != nil {
		return fmt.Errorf("router: login: %w", err)
	}

	if !strings.HasPrefix(h.currentCookie(), "Cookie=sid=") {
		if isBusyLogin(body) {
			return ErrBusy
		}
		return ErrLogin
	}

	return nil
}

func (h *Huawei) Logout(ctx context.Context) error {
	defer h.setCookie(guestCookie)

	token, err := h.post(ctx, "/html/ssmp/common/GetRandToken.asp", "")
	if err != nil {
		return fmt.Errorf("router: logout token: %w", err)
	}
	_, err = h.post(ctx, "/logout.cgi?RequestFile=html/logout.html", "x.X_HW_Token="+url.QueryEscape(strings.TrimSpace(token)))

	return err
}

func (h *Huawei) ListDevices(ctx context.Context) ([]Device, error) {
	body, err := h.post(ctx, "/html/bbsp/common/GetLanUserDevInfo.asp", "")
	if err != nil {
		return nil, err
	}
	return parseDevices(body), nil
}

func (h *Huawei) ListStations(ctx context.Context) ([]Station, error) {
	body, err := h.post(ctx, "/html/amp/wlaninfo/getassociateddeviceinfo.asp", "")
	if err != nil {
		return nil, err
	}
	return parseStations(body), nil
}

func (h *Huawei) ListSSIDs(ctx context.Context) ([]SSID, error) {
	// Both band pages list every SSID, so one page is enough...
	body, err := h.get(ctx, "/html/amp/wlanbasic/WlanBasic.asp?2G")
	if err != nil {
		return nil, err
	}
	return parseSSIDs(body), nil
}

func (h *Huawei) ReadTraffic(ctx context.Context) ([]Counter, error) {
	var counters []Counter

	wan, err := h.get(ctx, "/html/bbsp/common/get_wan_list_pppwanstat.asp")
	if err != nil {
		return nil, err
	}
	if c, ok := parseWANCounter(wan); ok {
		counters = append(counters, c)
	}

	wlan, err := h.get(ctx, "/html/amp/wlaninfo/wlaninfo.asp")
	if err != nil {
		return nil, err
	}

	return append(counters, parseSSIDCounters(wlan)...), nil
}

const macFilterPage = "/html/bbsp/wlanmacfilter/wlanmacfilter.asp"
const macFilterRequestFile = "&RequestFile=html/bbsp/wlanmacfilter/wlanmacfilter.asp"

func (h *Huawei) GetBlockedList(ctx context.Context) (BlockList, error) {
	body, err := h.get(ctx, macFilterPage)
	if err != nil {
		return BlockList{}, err
	}
	return parseBlockList(body), nil
}

// SetSSIDEnabled posts only y.Enable, as verified on 8 Dec 2026 (no radio restart)...
func (h *Huawei) SetSSIDEnabled(ctx context.Context, slot int, enabled bool) error {
	token, err := h.pageToken(ctx, "/html/amp/wlanbasic/WlanBasic.asp?"+bandOf(slot))
	if err != nil {
		return err
	}

	value := "0"
	if enabled {
		value = "1"
	}
	path := fmt.Sprintf("/set.cgi?y=InternetGatewayDevice.LANDevice.1.WLANConfiguration.%d&RequestFile=html/amp/wlanbasic/WlanBasic.asp", slot)
	_, err = h.post(ctx, path, "y.Enable="+value+"&x.X_HW_Token="+token)

	return err
}

func (h *Huawei) Block(ctx context.Context, mac, label string) error {
	list, err := h.GetBlockedList(ctx)
	if err != nil {
		return err
	}
	if !list.Blacklist {
		return fmt.Errorf("router: MAC filter is in whitelist mode; refusing to add a blacklist entry")
	}

	mac = NormalizeMAC(mac)
	for _, slot := range h.SSIDSlots {
		ssidName := "SSID-" + strconv.Itoa(slot)
		if list.has(mac, ssidName) {
			continue
		}
		token, err := h.pageToken(ctx, macFilterPage)
		if err != nil {
			return err
		}
		form := url.Values{
			"x.SourceMACAddress": {mac},
			"x.SSIDName":         {ssidName},
			"x.DeviceName":       {label},
			"x.Enable":           {"1"},
			"x.X_HW_Token":       {token},
		}
		if _, err := h.post(ctx, "/add.cgi?x=InternetGatewayDevice.X_HW_Security.WLANMacFilter"+macFilterRequestFile, form.Encode()); err != nil {
			return err
		}
	}

	if list.Enabled {
		return nil
	}

	return h.setMacFilter(ctx, true)
}

func (h *Huawei) Unblock(ctx context.Context, mac string) error {
	list, err := h.GetBlockedList(ctx)
	if err != nil {
		return err
	}

	mac = NormalizeMAC(mac)
	var parts []string
	remaining := 0
	for _, e := range list.Entries {
		if e.MAC == mac {
			parts = append(parts, url.QueryEscape(e.Domain)+"=")
		} else {
			remaining++
		}
	}

	if len(parts) > 0 {
		token, err := h.pageToken(ctx, macFilterPage)
		if err != nil {
			return err
		}
		body := strings.Join(parts, "&") + "&x.X_HW_Token=" + token
		if _, err := h.post(ctx, "/del.cgi?x=InternetGatewayDevice.X_HW_Security.WLANMacFilter"+macFilterRequestFile, body); err != nil {
			return err
		}
	}

	if remaining == 0 && list.Enabled {
		return h.setMacFilter(ctx, false)
	}

	return nil
}

func (h *Huawei) setMacFilter(ctx context.Context, on bool) error {
	token, err := h.pageToken(ctx, macFilterPage)
	if err != nil {
		return err
	}
	value := "0"
	if on {
		value = "1"
	}
	_, err = h.post(ctx, "/set.cgi?x=InternetGatewayDevice.X_HW_Security"+macFilterRequestFile, "x.WlanMacFilterRight="+value+"&x.X_HW_Token="+token)

	return err
}

func (l BlockList) has(mac, ssidName string) bool {
	for _, e := range l.Entries {
		if e.MAC == mac && e.SSIDName == ssidName {
			return true
		}
	}
	return false
}

func bandOf(slot int) string {
	if slot >= 5 {
		return "5G"
	}
	return "2G"
}

func (h *Huawei) pageToken(ctx context.Context, page string) (string, error) {
	body, err := h.get(ctx, page)
	if err != nil {
		return "", err
	}
	token := firstGroup(pageToken, body)
	if token == "" {
		return "", fmt.Errorf("router: no write token on %s (session expired?)", page)
	}

	return token, nil
}

func (h *Huawei) get(ctx context.Context, path string) (string, error) {
	return h.do(ctx, http.MethodGet, path, nil)
}

func (h *Huawei) post(ctx context.Context, path, form string) (string, error) {
	return h.do(ctx, http.MethodPost, path, strings.NewReader(form))
}

func (h *Huawei) do(ctx context.Context, method, path string, body io.Reader) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, h.BaseURL+path, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", h.currentCookie())
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", h.BaseURL+"/index.asp")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	res, err := h.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("router: %s %s: %w", method, stripQuery(path), err)
	}
	defer res.Body.Close()

	for _, c := range res.Header.Values("Set-Cookie") {
		if m := sessionCookie.FindStringSubmatch(c); m != nil {
			h.setCookie("Cookie=" + m[1])
		}
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode >= 400 {
		return "", fmt.Errorf("router: %s %s: HTTP %d", method, stripQuery(path), res.StatusCode)
	}

	return strings.TrimPrefix(string(data), "\xef\xbb\xbf"), nil
}

func (h *Huawei) currentCookie() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cookie == "" {
		return guestCookie
	}
	return h.cookie
}

func (h *Huawei) setCookie(c string) {
	h.mu.Lock()
	h.cookie = c
	h.mu.Unlock()
}

func stripQuery(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		return path[:i]
	}
	return path
}
