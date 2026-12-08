package actions

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/dnslog"
)

// FlushDNS writes buffered lookups, tagging each with the device that held the client IP.
func FlushDNS(ctx context.Context) error {
	queries, dropped := services.From(ctx).DNS.Drain()
	if dropped > 0 {
		Log(ctx, "warn", "dns", "%d query DNS terlewat (buffer penuh)", dropped)
	}
	return SaveDNSQueries(ctx, queries)
}

// SaveDNSQueries stores lookups, tagging each with the device that holds the client IP.
// Lookups from devices marked dns_log_excluded are dropped.
func SaveDNSQueries(ctx context.Context, queries []dnslog.Query) error {
	if len(queries) == 0 {
		return nil
	}

	var ips []string
	for _, q := range queries {
		if !slices.Contains(ips, q.ClientIP) {
			ips = append(ips, q.ClientIP)
		}
	}
	devices, err := model.Query[models.Device]().WhereIn("ip", ips).OrderByDesc("last_seen_at").Get(ctx)
	if err != nil {
		return fmt.Errorf("devices for dns: %w", err)
	}
	byIP := map[string]models.Device{}
	for _, d := range devices {
		if _, ok := byIP[*d.IP]; !ok {
			byIP[*d.IP] = d
		}
	}

	rows := make([]db.Values, 0, len(queries))
	for _, q := range queries {
		row := db.Values{
			"queried_at": q.At,
			"client_ip":  q.ClientIP,
			"mac":        nil,
			"port":       nil,
			"domain":     q.Domain,
			"qtype":      q.Type,
		}
		if d, ok := byIP[q.ClientIP]; ok {
			if d.DNSLogExcluded {
				continue
			}
			row["mac"] = d.MAC
			row["port"] = d.Port
		}
		rows = append(rows, row)
	}

	for chunk := range slices.Chunk(rows, 500) {
		if err := db.Table("dns_queries").Insert(ctx, chunk...); err != nil {
			return fmt.Errorf("save dns queries: %w", err)
		}
	}
	return nil
}

// RollupDNS rebuilds the per-day counts for days touched since `since` (days in the app's timezone).
func RollupDNS(ctx context.Context, since time.Time) error {
	tz := services.From(ctx).WifiMon.Location.String()
	_, err := db.Exec(ctx, `
		insert into dns_daily (day, client_ip, mac, port, domain, queries, first_at, last_at)
		select (queried_at at time zone 'UTC' at time zone ?)::date, client_ip, coalesce(mac, ''), coalesce(max(port), ''), domain,
			count(*), min(queried_at), max(queried_at)
		from dns_queries
		where queried_at >= ?
		group by 1, client_ip, coalesce(mac, ''), domain
		on conflict (day, client_ip, mac, domain) do update set
			queries = excluded.queries, port = excluded.port,
			first_at = least(dns_daily.first_at, excluded.first_at), last_at = excluded.last_at`,
		tz, startOfLocalDay(since, services.From(ctx).WifiMon.Location).UTC())
	return err
}

func startOfLocalDay(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}

// PruneDNS removes raw lookups past the retention window; daily rows are kept for a year.
func PruneDNS(ctx context.Context, now time.Time, retentionDays int) error {
	if _, err := db.Table("dns_queries").WhereLt("queried_at", now.AddDate(0, 0, -retentionDays)).Delete(ctx); err != nil {
		return err
	}
	_, err := db.Table("dns_daily").WhereLt("day", now.AddDate(-1, 0, 0).Format(time.DateOnly)).Delete(ctx)
	return err
}
