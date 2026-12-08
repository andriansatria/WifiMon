package models

import "time"

// Schedule is an ON window for an SSID on one weekday (0 = Sunday).
type Schedule struct {
	ID        int64     `json:"id"`
	SSIDSlot  int64     `json:"ssid_slot" db:"ssid_slot"`
	DayOfWeek int64     `json:"day_of_week"`
	StartsAt  string    `json:"starts_at"`
	EndsAt    string    `json:"ends_at"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// HolidaySetting is either a weekly holiday (DayOfWeek) or a single date.
type HolidaySetting struct {
	ID        int64      `json:"id"`
	DayOfWeek *int64     `json:"day_of_week"`
	Date      *time.Time `json:"date"`
	Label     *string    `json:"label"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// Override forces an SSID on or off for a while, above every schedule.
type Override struct {
	ID          int64      `json:"id"`
	SSIDSlot    int64      `json:"ssid_slot" db:"ssid_slot"`
	Enabled     bool       `json:"enabled"`
	StartsAt    time.Time  `json:"starts_at"`
	EndsAt      time.Time  `json:"ends_at"`
	Note        *string    `json:"note"`
	UserID      *int64     `json:"user_id"`
	CancelledAt *time.Time `json:"cancelled_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Setting struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var DayNames = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

func DayName(d int64) string {
	if d < 0 || int(d) >= len(DayNames) {
		return "?"
	}
	return DayNames[d]
}
