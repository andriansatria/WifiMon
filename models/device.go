// Package models defines the database models and their display helpers.
package models

import (
	"strconv"
	"strings"
	"time"
)

// Device is a client seen on the modem, identified by MAC.
type Device struct {
	ID             int64      `json:"id"`
	MAC            string     `json:"mac" db:"mac"`
	Alias          *string    `json:"alias"`
	HostName       *string    `json:"host_name"`
	IP             *string    `json:"ip" db:"ip"`
	Port           *string    `json:"port"`
	IPType         *string    `json:"ip_type" db:"ip_type"`
	DeviceGroupID  *int64     `json:"device_group_id"`
	Online         bool       `json:"online"`
	RandomMAC      bool       `json:"random_mac" db:"random_mac"`
	RSSI           *int64     `json:"rssi" db:"rssi"`
	Blocked        bool       `json:"blocked"`
	DNSLogExcluded bool       `json:"dns_log_excluded" db:"dns_log_excluded"`
	BlockedUntil   *time.Time `json:"blocked_until" db:"blocked_until"`
	FirstSeenAt    *time.Time `json:"first_seen_at"`
	LastSeenAt     *time.Time `json:"last_seen_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`

	DeviceGroup *DeviceGroup `json:"device_group,omitzero" model:"belongs_to"`
}

// Label is the name shown in the UI: the alias, else the modem's host name, else the MAC.
func (d Device) Label() string {
	if d.Alias != nil && *d.Alias != "" {
		return *d.Alias
	}
	if d.HostName != nil && *d.HostName != "" && *d.HostName != "--" {
		return *d.HostName
	}
	return d.MAC
}

// PortLabel turns the modem's port name into the SSID the user knows.
func (d Device) PortLabel() string {
	if d.Port == nil {
		return "-"
	}
	return PortLabel(*d.Port)
}

// SSIDNames maps a WLAN slot to its SSID name; services.New fills it from WIFIMON_SSID_NAMES.
var SSIDNames = map[int]string{}

// PortLabel turns the modem's port name (SSID2, LAN1) into a display label.
func PortLabel(port string) string {
	up := strings.ToUpper(port)
	if n, err := strconv.Atoi(strings.TrimPrefix(up, "SSID")); err == nil && strings.HasPrefix(up, "SSID") {
		return SlotLabel(n)
	}
	if up == "" || up == "--" {
		return "-"
	}
	return port
}

// SlotLabel is the display name of an SSID slot from WIFIMON_SSID_NAMES.
func SlotLabel(slot int) string {
	if name, ok := SSIDNames[slot]; ok && name != "" {
		return name
	}
	return "SSID " + strconv.Itoa(slot)
}

// IsRandomMAC reports a locally administered MAC, which phones use for private Wi-Fi addresses...
func IsRandomMAC(mac string) bool {
	if len(mac) < 2 {
		return false
	}
	var b byte
	for _, c := range strings.ToLower(mac[:2]) {
		b <<= 4
		switch {
		case c >= '0' && c <= '9':
			b |= byte(c - '0')
		case c >= 'a' && c <= 'f':
			b |= byte(c-'a') + 10
		}
	}
	return b&0x02 != 0
}

// DeviceGroup is a user-defined group of devices, e.g. "Anak".
type DeviceGroup struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PortName is the modem's port name for a WLAN slot, e.g. "SSID2".
func PortName(slot int) string {
	return "SSID" + strconv.Itoa(slot)
}
