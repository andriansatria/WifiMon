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
	"app/tests"
)

func TestTemporaryBlocksAreLiftedAutomatically(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	device := createDevice(t, ctx, "02:00:00:00:00:41", "192.0.2.41", "SSID2")
	client.TravelTo(time.Date(2026, 12, 9, 8, 0, 0, 0, jakarta))

	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{"minutes": {"5"}}).AssertRedirect("/perangkat/" + itoa(device.ID))
	client.AssertDatabaseHas("control_actions", db.Values{"kind": models.ActionBlock, "target": device.MAC, "status": models.StatusPending})
	client.ActingAs(&user).Get("/perangkat/" + itoa(device.ID)).AssertOK().AssertSee("dibuka otomatis pukul").AssertSee("08:05").AssertSee("Buka sekarang")

	// Not yet due: nothing to lift.
	client.TravelTo(time.Date(2026, 12, 9, 8, 4, 0, 0, jakarta))
	if err := actions.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("control_actions", db.Values{"kind": models.ActionUnblock, "target": device.MAC})

	client.TravelTo(time.Date(2026, 12, 9, 8, 5, 30, 0, jakarta))
	if err := actions.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("control_actions", db.Values{"kind": models.ActionUnblock, "target": device.MAC, "source": "timer", "status": models.StatusPending})
	client.AssertDatabaseHas("activity_logs", db.Values{"category": "kontrol", "message": "Blokir sementara berakhir, dibuka otomatis (" + device.MAC + ")"})

	fresh, err := model.Find[models.Device](ctx, device.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.BlockedUntil != nil {
		t.Fatalf("blocked_until should be cleared, got %v", fresh.BlockedUntil)
	}

	// A second expiry run must not queue another unblock.
	if err := actions.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := db.Table("control_actions").WhereEq("kind", models.ActionUnblock).WhereEq("target", device.MAC).Count(ctx)
	if err != nil || n != 1 {
		t.Fatalf("want exactly one unblock, got %d (%v)", n, err)
	}
}

func TestTimersNeverLiftAPermanentBlock(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	device := createDevice(t, ctx, "02:00:00:00:00:42", "192.0.2.42", "SSID1")

	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{"minutes": {"0"}}).AssertRedirect("/perangkat/" + itoa(device.ID))
	client.Travel(48 * time.Hour)
	if err := actions.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("control_actions", db.Values{"kind": models.ActionUnblock, "target": device.MAC})

	// Once the modem reports the permanent block, a temporary block cannot shorten it.
	if _, err := db.Table("devices").WhereEq("id", device.ID).Update(ctx, db.Values{"blocked": true}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{"minutes": {"5"}}).AssertRedirect("/perangkat/" + itoa(device.ID))
	client.AssertDatabaseHas("devices", db.Values{"id": device.ID, "blocked_until": nil})
}

func TestUnblockingEndsATemporaryBlockEarly(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	device := createDevice(t, ctx, "02:00:00:00:00:43", "192.0.2.43", "SSID2")

	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{"minutes": {"60"}}).AssertRedirect("/perangkat/" + itoa(device.ID))
	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{"_method": {"DELETE"}}).AssertRedirect("/perangkat/" + itoa(device.ID))

	client.AssertDatabaseHas("devices", db.Values{"id": device.ID, "blocked_until": nil})
	client.AssertDatabaseHas("control_actions", db.Values{"kind": models.ActionUnblock, "target": device.MAC, "source": "manual"})

	client.Travel(2 * time.Hour)
	if err := actions.ExpireBlocks(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := db.Table("control_actions").WhereEq("kind", models.ActionUnblock).WhereEq("target", device.MAC).Count(ctx)
	if err != nil || n != 1 {
		t.Fatalf("want only the manual unblock, got %d (%v)", n, err)
	}
}

func TestBlockLengthsAreValidated(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	device := createDevice(t, client.Context(), "02:00:00:00:00:44", "192.0.2.44", "SSID1")

	client.ActingAs(&user).From("/perangkat/"+itoa(device.ID)).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{"minutes": {"7"}}).AssertRedirectBackWithErrors("minutes")
	client.AssertDatabaseMissing("control_actions", db.Values{"target": device.MAC})
}

func TestRenamingADeviceIsLogged(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	device := createDevice(t, client.Context(), "02:00:00:00:00:45", "192.0.2.45", "SSID1")

	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID), url.Values{"_method": {"PUT"}, "alias": {"TV Ruang Tengah"}}).AssertRedirect("/perangkat/" + itoa(device.ID))
	client.AssertDatabaseHas("activity_logs", db.Values{"category": "perangkat", "message": "Nama perangkat 02:00:00:00:00:45 diubah: 02:00:00:00:00:45 → TV Ruang Tengah"})
}
