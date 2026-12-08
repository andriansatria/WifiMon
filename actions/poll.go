package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/services"
	"app/support/router"
)

// RouterStatus is what the dashboard shows about the agent's last modem session.
type RouterStatus struct {
	LastOK      *time.Time `json:"last_ok"`
	LastAttempt time.Time  `json:"last_attempt"`
	LastError   string     `json:"last_error"`
	Busy        bool       `json:"busy"`
	Writes      bool       `json:"writes"`
}

// RouterCycle is one modem session: traffic counters every time, the device list when it's due,
// and any pending control actions. It always logs out, through the queue...
func RouterCycle(ctx context.Context) error {
	svc := services.From(ctx)
	now := date.Now(ctx)

	var lastCycle, lastDevices time.Time
	if err := Setting(ctx, "poll.cycle_at", &lastCycle); err != nil {
		return err
	}
	if err := Setting(ctx, "poll.devices_at", &lastDevices); err != nil {
		return err
	}

	pending, err := db.Table("control_actions").WhereEq("status", models.StatusPending).Count(ctx)
	if err != nil {
		return err
	}
	if pending == 0 && now.Sub(lastCycle) < svc.WifiMon.TrafficInterval-2*time.Second {
		return nil
	}
	if err := PutSetting(ctx, "poll.cycle_at", now); err != nil {
		return err
	}
	devicesDue := now.Sub(lastDevices) >= svc.WifiMon.DeviceInterval-5*time.Second

	cycleErr := svc.Router.Do(ctx, func(d router.Driver) error {
		counters, err := d.ReadTraffic(ctx)
		if err != nil {
			return fmt.Errorf("read traffic: %w", err)
		}
		if err := RecordCounters(ctx, now, counters); err != nil {
			return err
		}

		if devicesDue {
			if err := pollDevices(ctx, d, now); err != nil {
				return err
			}
		}

		if pending > 0 {
			return ExecutePending(ctx, d)
		}
		return nil
	})

	status := RouterStatus{LastAttempt: now, Writes: svc.Router.Writes()}
	_ = Setting(ctx, "router.status", &status)
	status.LastAttempt, status.Writes = now, svc.Router.Writes()
	status.Busy = errors.Is(cycleErr, router.ErrBusy)
	status.LastError = ""
	if cycleErr != nil {
		status.LastError = cycleErr.Error()
		if !status.Busy {
			Log(ctx, "error", "poller", "Gagal membaca modem: %v", cycleErr)
		}
	} else {
		status.LastOK = &now
	}
	if err := PutSetting(ctx, "router.status", status); err != nil {
		return err
	}

	if status.Busy {
		slog.InfoContext(ctx, "modem busy (another admin logged in); backing off")
		return nil
	}
	return cycleErr
}

func pollDevices(ctx context.Context, d router.Driver, now time.Time) error {
	devices, err := d.ListDevices(ctx)
	if err != nil {
		return fmt.Errorf("list devices: %w", err)
	}
	stations, err := d.ListStations(ctx)
	if err != nil {
		return fmt.Errorf("list stations: %w", err)
	}
	ssids, err := d.ListSSIDs(ctx)
	if err != nil {
		return fmt.Errorf("list ssids: %w", err)
	}
	blocked, err := d.GetBlockedList(ctx)
	if err != nil {
		return fmt.Errorf("read mac filter: %w", err)
	}

	if err := SaveDevices(ctx, now, devices, stations, blocked); err != nil {
		return err
	}
	if err := saveSSIDs(ctx, ssids); err != nil {
		return err
	}
	return PutSetting(ctx, "poll.devices_at", now)
}

// SaveDevices upserts the modem's device list and marks everything else offline.
func SaveDevices(ctx context.Context, now time.Time, devices []router.Device, stations []router.Station, blocked router.BlockList) error {
	rssi := map[string]int{}
	for _, s := range stations {
		rssi[s.MAC] = s.RSSI
	}
	isBlocked := map[string]bool{}
	for _, e := range blocked.Entries {
		isBlocked[e.MAC] = true
	}

	devices = uniqueByMAC(devices)
	seen := make([]string, 0, len(devices))
	rows := make([]db.Values, 0, len(devices))
	for _, dev := range devices {
		seen = append(seen, dev.MAC)
		row := db.Values{
			"mac":           dev.MAC,
			"host_name":     nullable(dev.HostName),
			"ip":            nullable(dev.IP),
			"port":          nullable(dev.Port),
			"ip_type":       nullable(dev.IPType),
			"online":        dev.Online,
			"random_mac":    models.IsRandomMAC(dev.MAC),
			"rssi":          nil,
			"blocked":       isBlocked[dev.MAC],
			"first_seen_at": now,
			"last_seen_at":  nil,
			"created_at":    now,
			"updated_at":    now,
		}
		if r, ok := rssi[dev.MAC]; ok {
			row["rssi"] = r
		}
		if dev.Online {
			row["last_seen_at"] = now
		}
		rows = append(rows, row)
	}

	if len(rows) > 0 {
		_, err := db.Table("devices").UpsertSet(ctx, rows, []string{"mac"}, db.Values{
			"host_name":    db.Raw("coalesce(?, devices.host_name)", db.Excluded("host_name")),
			"ip":           db.Raw("coalesce(?, devices.ip)", db.Excluded("ip")),
			"port":         db.Raw("coalesce(?, devices.port)", db.Excluded("port")),
			"ip_type":      db.Excluded("ip_type"),
			"online":       db.Excluded("online"),
			"random_mac":   db.Excluded("random_mac"),
			"rssi":         db.Excluded("rssi"),
			"blocked":      db.Excluded("blocked"),
			"last_seen_at": db.Raw("coalesce(?, devices.last_seen_at)", db.Excluded("last_seen_at")),
			"updated_at":   db.Excluded("updated_at"),
		})
		if err != nil {
			return fmt.Errorf("save devices: %w", err)
		}
	}

	offline := db.Table("devices").WhereEq("online", true)
	if len(seen) > 0 {
		offline = offline.WhereNotIn("mac", seen)
	}
	_, err := offline.Update(ctx, db.Values{"online": false, "rssi": nil, "updated_at": now})
	return err
}

// uniqueByMAC keeps one entry per MAC, preferring the online one; the modem can list a MAC twice...
func uniqueByMAC(devices []router.Device) []router.Device {
	index := map[string]int{}
	var out []router.Device
	for _, d := range devices {
		if d.MAC == "" {
			continue
		}
		if i, ok := index[d.MAC]; ok {
			if d.Online && !out[i].Online {
				out[i] = d
			}
			continue
		}
		index[d.MAC] = len(out)
		out = append(out, d)
	}
	return out
}

func saveSSIDs(ctx context.Context, ssids []router.SSID) error {
	var previous []router.SSID
	if err := Setting(ctx, "router.ssids", &previous); err != nil {
		return err
	}
	was := map[int]bool{}
	for _, s := range previous {
		was[s.Slot] = s.Enabled
	}
	for _, s := range ssids {
		if old, ok := was[s.Slot]; ok && old != s.Enabled {
			state := "mati"
			if s.Enabled {
				state = "nyala"
			}
			Log(ctx, "info", "modem", "SSID %s sekarang %s (terbaca dari modem)", models.SlotLabel(s.Slot), state)
		}
	}
	return PutSetting(ctx, "router.ssids", ssids)
}

func nullable(s string) any {
	if s == "" || s == "--" {
		return nil
	}
	return s
}
