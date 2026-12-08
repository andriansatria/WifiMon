package commands

import (
	"context"

	"go.laravel.com/console"

	"app/services"
	"app/support/router"
)

// Probe runs one read-only modem session and prints counts only (no MACs or IPs).
type Probe struct{}

func (*Probe) Name() string { return "router:probe" }
func (*Probe) Description() string {
	return "Log in to the modem, read devices/SSIDs/traffic once (read-only), log out"
}

func (*Probe) Run(ctx context.Context, c *console.Console) error {
	return services.From(ctx).Router.Do(ctx, func(d router.Driver) error {
		devices, err := d.ListDevices(ctx)
		if err != nil {
			return err
		}
		online := 0
		for _, dev := range devices {
			if dev.Online {
				online++
			}
		}
		c.Infof("Perangkat: %d (online %d)", len(devices), online)

		stations, err := d.ListStations(ctx)
		if err != nil {
			return err
		}
		c.Infof("Stasiun Wi-Fi langsung: %d", len(stations))

		ssids, err := d.ListSSIDs(ctx)
		if err != nil {
			return err
		}
		for _, s := range ssids {
			c.Infof("SSID slot %d enabled=%v", s.Slot, s.Enabled)
		}

		counters, err := d.ReadTraffic(ctx)
		if err != nil {
			return err
		}
		for _, k := range counters {
			c.Infof("Counter %s: down=%d up=%d", k.Source, k.Down, k.Up)
		}

		blocked, err := d.GetBlockedList(ctx)
		if err != nil {
			return err
		}
		c.Infof("MAC filter: aktif=%v blacklist=%v entri=%d", blocked.Enabled, blocked.Blacklist, len(blocked.Entries))
		return nil
	})
}
