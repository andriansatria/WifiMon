// Package actions holds WifiMon's domain logic: polling the modem, recording traffic,
// deciding the kids SSID state, queueing and executing control actions, and storing DNS lookups.
// Handlers and agent ticks call these functions; they take a context that carries the services.
package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Setting reads a JSON value stored under key into dst; a missing key leaves dst untouched.
func Setting(ctx context.Context, key string, dst any) error {
	values, err := db.Table("settings").WhereEq("key", key).Pluck[string](ctx, "value")
	if err != nil {
		return fmt.Errorf("read setting %s: %w", key, err)
	}
	if len(values) == 0 {
		return nil
	}
	return json.Unmarshal([]byte(values[0]), dst)
}

// PutSetting stores value as JSON under key.
func PutSetting(ctx context.Context, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	_, err = db.Table("settings").Upsert(ctx,
		[]db.Values{{"key": key, "value": string(data), "created_at": now, "updated_at": now}},
		[]string{"key"},
		[]string{"value", "updated_at"},
	)
	if err != nil {
		return fmt.Errorf("write setting %s: %w", key, err)
	}
	return nil
}

// Log writes a line to the activity log shown on the "Log aktivitas" page.
func Log(ctx context.Context, level, category, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if i := strings.Index(msg, " (SQL:"); i > 0 {
		msg = msg[:i]
	}
	if r := []rune(msg); len(r) > 300 {
		msg = string(r[:300]) + "…"
	}
	err := db.Table("activity_logs").Insert(ctx, db.Values{
		"level":      level,
		"category":   category,
		"message":    msg,
		"created_at": date.Now(ctx),
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.WarnContext(ctx, "activity log write failed", "error", err, "message", msg)
	}
}
