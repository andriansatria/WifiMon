package actions

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/router"
)

// QueueAction records a change for the agent to carry out in its next modem session.
func QueueAction(ctx context.Context, kind, target, source, reason string, userID *int64) error {
	action := models.ControlAction{
		Kind:   kind,
		Target: target,
		Source: source,
		Status: models.StatusPending,
		Reason: &reason,
		UserID: userID,
	}
	if err := model.Create(ctx, &action); err != nil {
		return fmt.Errorf("queue %s: %w", kind, err)
	}
	return nil
}

// ExecutePending runs every pending action through d, which is guarded by WIFIMON_ROUTER_WRITE.
func ExecutePending(ctx context.Context, d router.Driver) error {
	pending, err := model.Query[models.ControlAction]().WhereEq("status", models.StatusPending).OrderBy("id").Limit(20).Get(ctx)
	if err != nil {
		return err
	}

	for _, a := range pending {
		runErr := execute(ctx, d, a)

		status, errText := models.StatusDone, ""
		switch {
		case errors.Is(runErr, router.ErrDryRun):
			status = models.StatusDryRun
		case runErr != nil:
			status, errText = models.StatusFailed, runErr.Error()
		}

		values := db.Values{"status": status, "executed_at": date.Now(ctx)}
		if errText != "" {
			values["error"] = errText
		}
		if err := model.Update(ctx, &a, values); err != nil {
			return err
		}

		if status == models.StatusDone && (a.Kind == models.ActionBlock || a.Kind == models.ActionUnblock) {
			if _, err := db.Table("devices").WhereEq("mac", a.Target).Update(ctx, db.Values{"blocked": a.Kind == models.ActionBlock}); err != nil {
				return err
			}
		}

		level := "info"
		if status == models.StatusFailed {
			level = "error"
		}
		Log(ctx, level, "kontrol", "%s %s → %s%s", a.KindLabel(), targetLabel(a), a.StatusLabel(), suffix(errText))
	}

	return nil
}

func execute(ctx context.Context, d router.Driver, a models.ControlAction) error {
	switch a.Kind {
	case models.ActionSSIDOn, models.ActionSSIDOff:
		slot, err := strconv.Atoi(a.Target)
		if err != nil {
			return fmt.Errorf("bad SSID slot %q", a.Target)
		}
		return d.SetSSIDEnabled(ctx, slot, a.Kind == models.ActionSSIDOn)
	case models.ActionBlock:
		return d.Block(ctx, a.Target, "wifimon")
	case models.ActionUnblock:
		return d.Unblock(ctx, a.Target)
	}
	return fmt.Errorf("unknown action %q", a.Kind)
}

func targetLabel(a models.ControlAction) string {
	if a.Kind == models.ActionSSIDOn || a.Kind == models.ActionSSIDOff {
		n, _ := strconv.Atoi(a.Target)
		return models.SlotLabel(n)
	}
	return a.Target
}

func suffix(errText string) string {
	if errText == "" {
		return ""
	}
	return ": " + errText
}
