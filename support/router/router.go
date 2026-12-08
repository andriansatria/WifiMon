// Package router talks to the home modem. Every modem session goes through a
// Queue so only one admin session is ever open, and every write goes through
// a Guard so nothing changes on the modem unless writes are switched on.
package router

import (
	"context"
	"errors"
)

var (
	// ErrBusy means the modem refused the login because another admin is logged in.
	ErrBusy = errors.New("router: another admin session is active")
	// ErrDryRun means a write was skipped because WIFIMON_ROUTER_WRITE is off.
	ErrDryRun = errors.New("router: write skipped (dry-run)")
	// ErrLogin means the modem rejected the credentials or the login flow failed.
	ErrLogin = errors.New("router: login failed")
)

// Device is one entry of the modem's LAN user list.
type Device struct {
	MAC      string
	IP       string
	HostName string
	Port     string
	Online   bool
	IPType   string
	DevType  string
	Duration string
}

// Station is a Wi-Fi client associated directly to the modem's radios.
type Station struct {
	MAC    string
	IP     string
	Name   string
	Slot   int
	RSSI   int
	RxRate int
	TxRate int
	Uptime int64
}

// SSID is one WLANConfiguration slot.
type SSID struct {
	Slot    int
	Name    string
	Enabled bool
}

// Counter holds cumulative byte counters for one traffic source, seen from the user side:
// Down is traffic towards the clients, Up is traffic from the clients.
type Counter struct {
	Source string
	Down   uint64
	Up     uint64
	Wrap32 bool
}

// BlockEntry is one Wi-Fi MAC filter entry.
type BlockEntry struct {
	Domain   string
	SSIDName string
	Name     string
	MAC      string
}

// BlockList is the Wi-Fi MAC filter state.
type BlockList struct {
	Enabled   bool
	Blacklist bool
	Entries   []BlockEntry
}

// Driver is a modem model. Reads may run freely; writes must only be reached through a Guard.
type Driver interface {
	Login(ctx context.Context) error
	Logout(ctx context.Context) error

	ListDevices(ctx context.Context) ([]Device, error)
	ListStations(ctx context.Context) ([]Station, error)
	ListSSIDs(ctx context.Context) ([]SSID, error)
	ReadTraffic(ctx context.Context) ([]Counter, error)
	GetBlockedList(ctx context.Context) (BlockList, error)

	SetSSIDEnabled(ctx context.Context, slot int, enabled bool) error
	Block(ctx context.Context, mac, label string) error
	Unblock(ctx context.Context, mac string) error
}
