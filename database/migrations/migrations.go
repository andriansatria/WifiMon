// Package migrations lists the forward-only schema migrations, in order.
package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_08_000000_create_wifimon_tables", Run: createWifimonTables},
	{Name: "2026_12_09_000000_add_dns_log_excluded_to_devices", Run: addDNSLogExcludedToDevices},
	{Name: "2026_12_09_010000_add_blocked_until_to_devices", Run: addBlockedUntilToDevices},
}
