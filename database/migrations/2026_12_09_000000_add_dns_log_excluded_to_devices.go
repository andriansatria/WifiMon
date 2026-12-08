package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDNSLogExcludedToDevices(ctx context.Context) error {
	return schema.Alter(ctx, "devices", func(table *schema.Blueprint) {
		table.Boolean("dns_log_excluded").Default(false)
	})
}
