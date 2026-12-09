package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// BlockDevice queues a MAC block. With minutes > 0 the block is temporary: blocked_until is
// stored and ExpireBlocks queues the unblock once it passes. minutes = 0 blocks until unblocked.
func BlockDevice(ctx context.Context, device models.Device, minutes int, userID *int64) error {
	var until any
	reason := "Blokir manual (" + device.Label() + ")"
	if minutes > 0 {
		t := date.Now(ctx).Add(time.Duration(minutes) * time.Minute)
		until = t
		reason = fmt.Sprintf("Blokir sementara %s (%s) sampai %s", durationLabel(minutes), device.Label(), localClock(ctx, t))
	}

	if _, err := db.Table("devices").WhereEq("id", device.ID).Update(ctx, db.Values{"blocked_until": until}); err != nil {
		return err
	}
	if err := QueueAction(ctx, models.ActionBlock, device.MAC, "manual", reason, userID); err != nil {
		return err
	}
	Log(ctx, "info", "kontrol", "%s", reason)
	return nil
}

// UnblockDevice clears any temporary block and queues the unblock; source is "manual" or "timer".
func UnblockDevice(ctx context.Context, device models.Device, source string, userID *int64) error {
	if _, err := db.Table("devices").WhereEq("id", device.ID).Update(ctx, db.Values{"blocked_until": nil}); err != nil {
		return err
	}
	reason := "Buka blokir manual (" + device.Label() + ")"
	if source == "timer" {
		reason = "Blokir sementara berakhir, dibuka otomatis (" + device.Label() + ")"
	}
	if err := QueueAction(ctx, models.ActionUnblock, device.MAC, source, reason, userID); err != nil {
		return err
	}
	Log(ctx, "info", "kontrol", "%s", reason)
	return nil
}

// ExpireBlocks unblocks every device whose temporary block has passed. The deadline lives in the
// database, so a block that ends while the agent is stopped is lifted on its next tick.
func ExpireBlocks(ctx context.Context) error {
	due, err := model.Query[models.Device]().WhereNotNull("blocked_until").WhereLe("blocked_until", date.Now(ctx)).Get(ctx)
	if err != nil {
		return err
	}
	for _, d := range due {
		if err := UnblockDevice(ctx, d, "timer", nil); err != nil {
			return err
		}
	}
	return nil
}

func durationLabel(minutes int) string {
	if minutes%60 == 0 {
		return fmt.Sprintf("%d jam", minutes/60)
	}
	return fmt.Sprintf("%d menit", minutes)
}

func localClock(ctx context.Context, t time.Time) string {
	return t.In(services.From(ctx).WifiMon.Location).Format("15:04")
}
