package migrations

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createWifimonTables(ctx context.Context) error {
	steps := []func(context.Context) error{
		createDeviceTables,
		createScheduleTables,
		createControlTables,
		createTrafficTables,
		createDNSTables,
		seedWeeklyHolidays,
	}
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}

func createDeviceTables(ctx context.Context) error {
	err := schema.Create(ctx, "device_groups", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("description").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "devices", func(table *schema.Blueprint) {
		table.ID()
		table.String("mac").Length(17).Unique()
		table.String("alias").Nullable()
		table.String("host_name").Nullable()
		table.String("ip").Length(45).Nullable()
		table.String("port").Length(16).Nullable()
		table.String("ip_type").Length(16).Nullable()
		table.ForeignID("device_group_id").Nullable().Constrained().NullOnDelete()
		table.Boolean("online").Default(false)
		table.Boolean("random_mac").Default(false)
		table.Integer("rssi").Nullable()
		table.Boolean("blocked").Default(false)
		table.Timestamp("first_seen_at").Nullable()
		table.Timestamp("last_seen_at").Nullable()
		table.Timestamps()

		table.Index("online", "port")
	})
}

func createScheduleTables(ctx context.Context) error {
	err := schema.Create(ctx, "schedules", func(table *schema.Blueprint) {
		table.ID()
		table.Integer("ssid_slot").Default(2)
		table.SmallInteger("day_of_week")
		table.String("starts_at").Length(5)
		table.String("ends_at").Length(5)
		table.Boolean("enabled").Default(true)
		table.Timestamps()

		table.Index("ssid_slot", "day_of_week")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "holiday_settings", func(table *schema.Blueprint) {
		table.ID()
		table.SmallInteger("day_of_week").Nullable()
		table.Date("date").Nullable()
		table.String("label").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "overrides", func(table *schema.Blueprint) {
		table.ID()
		table.Integer("ssid_slot").Default(2)
		table.Boolean("enabled")
		table.Timestamp("starts_at")
		table.Timestamp("ends_at")
		table.String("note").Nullable()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("cancelled_at").Nullable()
		table.Timestamps()

		table.Index("ssid_slot", "ends_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "settings", func(table *schema.Blueprint) {
		table.String("key").Primary()
		table.Text("value")
		table.Timestamps()
	})
}

func createControlTables(ctx context.Context) error {
	err := schema.Create(ctx, "control_actions", func(table *schema.Blueprint) {
		table.ID()
		table.String("kind").Length(32)
		table.String("target").Length(64)
		table.String("source").Length(16)
		table.String("status").Length(16).Default("pending")
		table.Text("reason").Nullable()
		table.Text("error").Nullable()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("executed_at").Nullable()
		table.Timestamps()

		table.Index("status", "created_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "activity_logs", func(table *schema.Blueprint) {
		table.ID()
		table.String("level").Length(8).Default("info")
		table.String("category").Length(32)
		table.Text("message")
		table.Timestamp("created_at")

		table.Index("created_at")
	})
}

func createTrafficTables(ctx context.Context) error {
	err := schema.Create(ctx, "traffic_samples", func(table *schema.Blueprint) {
		table.ID()
		table.String("source").Length(16)
		table.Timestamp("sampled_at")
		table.BigInteger("down_counter")
		table.BigInteger("up_counter")
		table.BigInteger("down_bytes").Default(0)
		table.BigInteger("up_bytes").Default(0)
		table.Double("down_bps").Default(0)
		table.Double("up_bps").Default(0)
		table.Integer("interval_seconds").Default(0)

		table.Index("source", "sampled_at")
		table.Index("sampled_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "traffic_hourly", func(table *schema.Blueprint) {
		table.ID()
		table.String("source").Length(16)
		table.Timestamp("hour")
		table.BigInteger("down_bytes").Default(0)
		table.BigInteger("up_bytes").Default(0)
		table.Double("avg_down_bps").Default(0)
		table.Double("avg_up_bps").Default(0)
		table.Double("max_down_bps").Default(0)
		table.Double("max_up_bps").Default(0)
		table.Integer("samples").Default(0)

		table.Unique("source", "hour")
	})
}

func createDNSTables(ctx context.Context) error {
	err := schema.Create(ctx, "dns_queries", func(table *schema.Blueprint) {
		table.ID()
		table.Timestamp("queried_at")
		table.String("client_ip").Length(45)
		table.String("mac").Length(17).Nullable()
		table.String("port").Length(16).Nullable()
		table.String("domain")
		table.String("qtype").Length(10)

		table.Index("queried_at")
		table.Index("mac", "queried_at")
		table.Index("domain")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "dns_daily", func(table *schema.Blueprint) {
		table.ID()
		table.Date("day")
		table.String("client_ip").Length(45)
		table.String("mac").Length(17).Default("")
		table.String("port").Length(16).Default("")
		table.String("domain")
		table.Integer("queries").Default(0)
		table.Timestamp("first_at")
		table.Timestamp("last_at")

		table.Unique("day", "client_ip", "mac", "domain")
		table.Index("day", "domain")
	})
}

func seedWeeklyHolidays(ctx context.Context) error {
	now := date.Now(ctx)

	return db.Table("holiday_settings").Insert(ctx,
		db.Values{"day_of_week": 6, "label": "Sabtu", "created_at": now, "updated_at": now},
		db.Values{"day_of_week": 0, "label": "Minggu", "created_at": now, "updated_at": now},
	)
}
