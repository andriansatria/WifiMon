package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/router"
)

// RecordCounters stores one sample per source with the bytes and rate since that source's previous sample.
// A 32-bit SSID counter that went backwards wrapped; a 64-bit one that went backwards was reset (reboot)...
func RecordCounters(ctx context.Context, now time.Time, counters []router.Counter) error {
	rows := make([]db.Values, 0, len(counters))
	for _, c := range counters {
		row := db.Values{
			"source":           c.Source,
			"sampled_at":       now,
			"down_counter":     int64(c.Down),
			"up_counter":       int64(c.Up),
			"down_bytes":       0,
			"up_bytes":         0,
			"down_bps":         0.0,
			"up_bps":           0.0,
			"interval_seconds": 0,
		}

		prev, err := model.Query[models.TrafficSample]().
			WhereEq("source", c.Source).
			WhereLt("sampled_at", now).
			WhereGt("sampled_at", now.Add(-10*time.Minute)).
			OrderByDesc("sampled_at").
			First(ctx)
		if err == nil {
			secs := now.Sub(prev.SampledAt).Seconds()
			down, okDown := delta(uint64(prev.DownCounter), c.Down, c.Wrap32)
			up, okUp := delta(uint64(prev.UpCounter), c.Up, c.Wrap32)
			if secs >= 1 && okDown && okUp {
				row["down_bytes"] = int64(down)
				row["up_bytes"] = int64(up)
				row["down_bps"] = float64(down) * 8 / secs
				row["up_bps"] = float64(up) * 8 / secs
				row["interval_seconds"] = int64(secs + 0.5)
			}
		} else if !db.IsNotFound(err) {
			return fmt.Errorf("previous sample: %w", err)
		}

		rows = append(rows, row)
	}

	if len(rows) == 0 {
		return nil
	}
	return db.Table("traffic_samples").Insert(ctx, rows...)
}

func delta(prev, cur uint64, wrap32 bool) (uint64, bool) {
	if cur >= prev {
		return cur - prev, true
	}
	if wrap32 && prev <= 1<<32 {
		return cur + (1 << 32) - prev, true
	}
	return 0, false
}

// RollupTraffic rebuilds the hourly rows for the hours touched since `since`.
func RollupTraffic(ctx context.Context, since time.Time) error {
	_, err := db.Exec(ctx, `
		insert into traffic_hourly (source, hour, down_bytes, up_bytes, avg_down_bps, avg_up_bps, max_down_bps, max_up_bps, samples)
		select source, date_trunc('hour', sampled_at), sum(down_bytes), sum(up_bytes),
			coalesce(avg(down_bps) filter (where interval_seconds > 0), 0),
			coalesce(avg(up_bps) filter (where interval_seconds > 0), 0),
			max(down_bps), max(up_bps), count(*)
		from traffic_samples
		where sampled_at >= date_trunc('hour', ?::timestamp)
		group by source, date_trunc('hour', sampled_at)
		on conflict (source, hour) do update set
			down_bytes = excluded.down_bytes, up_bytes = excluded.up_bytes,
			avg_down_bps = excluded.avg_down_bps, avg_up_bps = excluded.avg_up_bps,
			max_down_bps = excluded.max_down_bps, max_up_bps = excluded.max_up_bps,
			samples = excluded.samples`, since.UTC())
	return err
}

// PruneTraffic drops raw samples older than the given age; hourly rows stay.
func PruneTraffic(ctx context.Context, before time.Time) error {
	_, err := db.Table("traffic_samples").WhereLt("sampled_at", before).Delete(ctx)
	return err
}
