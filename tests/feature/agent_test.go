package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/support/dnslog"
	"app/support/router"
	"app/tests"
)

var jakarta = time.FixedZone("WIB", 7*3600)

func TestRouterCycleStoresDevicesAndTrafficRates(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := fakeRouter(ctx)
	fake.Set(func(f *router.Fake) {
		f.Devices = []router.Device{
			{MAC: "02:00:00:00:00:01", IP: "192.0.2.10", Port: "SSID2", Online: true, HostName: "kid-phone"},
			{MAC: "02:00:00:00:00:01", IP: "", Port: "SSID2", Online: false},
			{MAC: "02:00:00:00:00:02", IP: "192.0.2.11", Port: "SSID1", Online: false},
		}
		f.Counters = []router.Counter{{Source: "wan", Down: 1_000_000, Up: 100_000}, {Source: "ssid2", Down: 4_294_967_000, Up: 10, Wrap32: true}}
	})

	start := time.Date(2026, 12, 7, 10, 0, 0, 0, jakarta)
	client.TravelTo(start)
	if err := actions.RouterCycle(ctx); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("devices", 2)
	client.AssertDatabaseHas("devices", db.Values{"mac": "02:00:00:00:00:01", "online": true, "random_mac": true, "port": "SSID2"})

	fake.Set(func(f *router.Fake) {
		f.Counters = []router.Counter{{Source: "wan", Down: 7_000_000, Up: 400_000}, {Source: "ssid2", Down: 704, Up: 20, Wrap32: true}}
	})
	client.TravelTo(start.Add(60 * time.Second))
	if err := actions.RouterCycle(ctx); err != nil {
		t.Fatal(err)
	}

	wan, err := model.Query[models.TrafficSample]().WhereEq("source", "wan").OrderByDesc("sampled_at").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if wan.DownBytes != 6_000_000 || wan.DownBps != 800_000 {
		t.Errorf("wan delta %d bytes / %.0f bps, want 6000000 / 800000", wan.DownBytes, wan.DownBps)
	}

	kids, err := model.Query[models.TrafficSample]().WhereEq("source", "ssid2").OrderByDesc("sampled_at").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if kids.DownBytes != 1000 {
		t.Errorf("32-bit wrap: got %d bytes, want 1000", kids.DownBytes)
	}

	if fake.Logins != 2 || fake.Logouts != 2 {
		t.Errorf("want 2 logins and 2 logouts, got %d/%d", fake.Logins, fake.Logouts)
	}
	if err := actions.RollupTraffic(ctx, start.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("traffic_hourly", db.Values{"source": "wan", "down_bytes": 6_000_000})
}

func TestSchedulerQueuesSSIDOffAndDryRunNeverWritesToTheModem(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := fakeRouter(ctx)

	monday := time.Date(2026, 12, 7, 21, 0, 0, 0, jakarta)
	client.TravelTo(monday)
	if err := db.Table("schedules").Insert(ctx, db.Values{"ssid_slot": 2, "day_of_week": 1, "starts_at": "16:00", "ends_at": "20:00", "enabled": true, "created_at": monday, "updated_at": monday}); err != nil {
		t.Fatal(err)
	}

	if err := actions.RouterCycle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := actions.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("control_actions", db.Values{"kind": models.ActionSSIDOff, "target": "2", "status": models.StatusPending})

	client.TravelTo(monday.Add(time.Minute))
	if err := actions.RouterCycle(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("control_actions", db.Values{"kind": models.ActionSSIDOff, "status": models.StatusDryRun})
	if len(fake.Writes) != 0 {
		t.Fatalf("dry-run reached the modem: %v", fake.Writes)
	}

	if err := actions.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("control_actions", 1)
}

func TestOverridesWinOverTheSchedule(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	saturday := time.Date(2026, 12, 12, 10, 0, 0, 0, jakarta)
	client.TravelTo(saturday)

	client.ActingAs(&user).Post("/override", url.Values{"state": {"off"}, "minutes": {"60"}}).AssertRedirect("/")

	decision, err := actions.CurrentDecision(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if decision.Enabled || decision.Override == nil {
		t.Fatalf("override should switch the SSID off on a holiday: %+v", decision)
	}

	client.TravelTo(saturday.Add(61 * time.Minute))
	decision, err = actions.CurrentDecision(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Enabled {
		t.Fatalf("after the override, Saturday is a holiday and should be on: %+v", decision)
	}
}

func TestDecidePriorities(t *testing.T) {
	windows := []models.Schedule{{DayOfWeek: 1, StartsAt: "16:00", EndsAt: "20:00", Enabled: true}, {DayOfWeek: 2, StartsAt: "22:00", EndsAt: "02:00", Enabled: true}}
	in := actions.ScheduleInputs{
		Windows:    windows,
		WeeklyDays: map[time.Weekday]bool{time.Saturday: true, time.Sunday: true},
		Dates:      map[string]string{"2026-12-25": "Natal"},
	}

	cases := []struct {
		at   time.Time
		want bool
	}{
		{time.Date(2026, 12, 7, 17, 0, 0, 0, jakarta), true},
		{time.Date(2026, 12, 7, 20, 0, 0, 0, jakarta), false},
		{time.Date(2026, 12, 8, 23, 30, 0, 0, jakarta), true},
		{time.Date(2026, 12, 9, 9, 0, 0, 0, jakarta), true},
		{time.Date(2026, 12, 13, 3, 0, 0, 0, jakarta), true},
		{time.Date(2026, 12, 25, 3, 0, 0, 0, jakarta), true},
	}
	for _, c := range cases {
		if got := actions.Decide(c.at, jakarta, in); got.Enabled != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.at, got.Enabled, got.Reason, c.want)
		}
	}
}

func TestDNSQueriesAreTaggedWithTheDeviceAndRolledUp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := time.Date(2026, 12, 7, 19, 0, 0, 0, jakarta)
	client.TravelTo(now)
	device := createDevice(t, ctx, "02:00:00:00:00:01", "192.0.2.10", "SSID2")

	err := actions.SaveDNSQueries(ctx, []dnslog.Query{
		{At: now, ClientIP: "192.0.2.10", Domain: "youtube.com", Type: "A"},
		{At: now.Add(time.Second), ClientIP: "192.0.2.10", Domain: "youtube.com", Type: "AAAA"},
		{At: now, ClientIP: "192.0.2.99", Domain: "example.org", Type: "A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("dns_queries", db.Values{"domain": "youtube.com", "mac": device.MAC, "port": "SSID2"})

	if err := actions.RollupDNS(ctx, now); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("dns_daily", db.Values{"domain": "youtube.com", "mac": device.MAC, "queries": 2, "day": "2026-12-07"})

	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/situs?device=" + url.QueryEscape(device.MAC)).AssertOK().AssertSee("youtube.com")
}
