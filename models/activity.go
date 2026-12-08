package models

import (
	"strconv"
	"strings"
	"time"
)

const (
	ActionSSIDOn  = "ssid_on"
	ActionSSIDOff = "ssid_off"
	ActionBlock   = "block"
	ActionUnblock = "unblock"

	StatusPending = "pending"
	StatusDryRun  = "dry_run"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

// ControlAction is one change WifiMon wants on the modem; the agent executes pending ones.
type ControlAction struct {
	ID         int64      `json:"id"`
	Kind       string     `json:"kind"`
	Target     string     `json:"target"`
	Source     string     `json:"source"`
	Status     string     `json:"status" db:",default"`
	Reason     *string    `json:"reason"`
	Error      *string    `json:"error"`
	UserID     *int64     `json:"user_id"`
	ExecutedAt *time.Time `json:"executed_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// KindLabel is the Indonesian label of the action kind.
func (a ControlAction) KindLabel() string {
	switch a.Kind {
	case ActionSSIDOn:
		return "Nyalakan SSID"
	case ActionSSIDOff:
		return "Matikan SSID"
	case ActionBlock:
		return "Blokir perangkat"
	case ActionUnblock:
		return "Buka blokir"
	}
	return a.Kind
}

// StatusLabel is the Indonesian label of the action status.
func (a ControlAction) StatusLabel() string {
	switch a.Status {
	case StatusPending:
		return "Menunggu"
	case StatusDryRun:
		return "Dry-run"
	case StatusDone:
		return "Berhasil"
	case StatusFailed:
		return "Gagal"
	}
	return a.Status
}

// ActivityLog is one line of the "Log aktivitas" page.
type ActivityLog struct {
	ID        int64     `json:"id"`
	Level     string    `json:"level"`
	Category  string    `json:"category"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

// TrafficSample is one counter read for a traffic source and the rate since the previous read.
type TrafficSample struct {
	ID              int64     `json:"id"`
	Source          string    `json:"source"`
	SampledAt       time.Time `json:"sampled_at"`
	DownCounter     int64     `json:"down_counter"`
	UpCounter       int64     `json:"up_counter"`
	DownBytes       int64     `json:"down_bytes"`
	UpBytes         int64     `json:"up_bytes"`
	DownBps         float64   `json:"down_bps"`
	UpBps           float64   `json:"up_bps"`
	IntervalSeconds int64     `json:"interval_seconds"`
}

// TrafficHourly is the per-hour rollup of TrafficSample.
type TrafficHourly struct {
	ID         int64     `json:"id"`
	Source     string    `json:"source"`
	Hour       time.Time `json:"hour"`
	DownBytes  int64     `json:"down_bytes"`
	UpBytes    int64     `json:"up_bytes"`
	AvgDownBps float64   `json:"avg_down_bps"`
	AvgUpBps   float64   `json:"avg_up_bps"`
	MaxDownBps float64   `json:"max_down_bps"`
	MaxUpBps   float64   `json:"max_up_bps"`
	Samples    int64     `json:"samples"`
}

func (TrafficHourly) TableName() string { return "traffic_hourly" }

// DNSQuery is one DNS lookup made through the WifiMon forwarder.
type DNSQuery struct {
	ID        int64     `json:"id"`
	QueriedAt time.Time `json:"queried_at"`
	ClientIP  string    `json:"client_ip" db:"client_ip"`
	MAC       *string   `json:"mac" db:"mac"`
	Port      *string   `json:"port"`
	Domain    string    `json:"domain"`
	QType     string    `json:"qtype" db:"qtype"`
}

func (DNSQuery) TableName() string { return "dns_queries" }

// SourceLabel names a traffic source for the UI.
func SourceLabel(source string) string {
	switch source {
	case "wan":
		return "Internet (WAN)"
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(source, "ssid")); err == nil {
		return SlotLabel(n)
	}
	return source
}
