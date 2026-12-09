package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addBlockedUntilToDevices(ctx context.Context) error {
	return schema.Alter(ctx, "devices", func(table *schema.Blueprint) {
		table.Timestamp("blocked_until").Nullable()
	})
}
