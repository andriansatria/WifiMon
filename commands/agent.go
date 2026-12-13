package commands

import (
	"context"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/actions"
	"app/services"
	"app/support/dnslog"
)

// Agent is the one process that talks to the modem (poller, scheduler, control queue)
// and runs the DNS logger. Its periodic work lives in Ticks below...
type Agent struct{}

func (*Agent) Name() string { return "wifimon:agent" }
func (*Agent) Description() string {
	return "Run the modem poller, scheduler and DNS logger until stopped"
}
func (*Agent) LongRunning() bool { return true }
func (*Agent) WithTicks() bool   { return true }

func (*Agent) Run(ctx context.Context, c *console.Console) error {
	svc := services.From(ctx)
	mode := "DRY-RUN (WIFIMON_ROUTER_WRITE=false): tidak ada perubahan ke modem"
	if svc.WifiMon.RouterWrite {
		mode = "WRITE AKTIF: perubahan dikirim ke modem"
	}
	c.Infof("WifiMon agent berjalan. Mode kontrol: %s", mode)
	actions.Log(ctx, "info", "agent", "Agent mulai. Mode kontrol: %s", mode)

	if !svc.WifiMon.DNSEnabled {
		<-ctx.Done()
		return nil
	}

	cfg := svc.WifiMon
	c.Infof("DNS logger mendengarkan di %s, diteruskan ke %s, cache %d jawaban", cfg.DNSListen, strings.Join(cfg.DNSUpstreams, " lalu "), cfg.DNSCacheSize)
	server := &dnslog.Server{
		Listen:    cfg.DNSListen,
		Upstreams: cfg.DNSUpstreams,
		Cache:     dnslog.NewCache(cfg.DNSCacheSize, cfg.DNSCacheMinTTL, cfg.DNSCacheMaxTTL, cfg.DNSCacheNegTTL),
		Buffer:    svc.DNS,
		Now:       func() time.Time { return date.Now(ctx) },
	}
	if err := server.Run(ctx); err != nil {
		actions.Log(ctx, "error", "dns", "DNS logger berhenti: %v", err)
		c.Errorf("DNS logger gagal: %v", err)
		<-ctx.Done()
	}
	return nil
}

func onAgent(host laravel.Host) bool {
	return host.IsCommand() && host.Command == "wifimon:agent"
}

// Ticks are the agent's periodic jobs. Ticks never overlap themselves, and every modem
// session goes through the single router queue...
var Ticks = []laravel.Tick{
	{Name: "wifimon-router-cycle", Every: 15 * time.Second, Immediately: true, When: onAgent, Run: actions.RouterCycle},
	{Name: "wifimon-reconcile", Every: time.Minute, When: onAgent, Run: actions.Reconcile},
	{Name: "wifimon-block-expiry", Every: 30 * time.Second, When: onAgent, Run: actions.ExpireBlocks},
	{Name: "wifimon-dns-flush", Every: 5 * time.Second, RunOnShutdown: true, When: onAgent, Run: actions.FlushDNS},
	{Name: "wifimon-rollup", Every: 5 * time.Minute, Immediately: true, When: onAgent, Run: rollup},
	{Name: "wifimon-prune", Every: time.Hour, When: onAgent, Run: prune},
}

func rollup(ctx context.Context) error {
	now := date.Now(ctx)
	if err := actions.RollupTraffic(ctx, now.Add(-2*time.Hour)); err != nil {
		return err
	}
	return actions.RollupDNS(ctx, now.Add(-time.Hour))
}

func prune(ctx context.Context) error {
	now := date.Now(ctx)
	if err := actions.PruneTraffic(ctx, now.AddDate(0, 0, -14)); err != nil {
		return err
	}
	return actions.PruneDNS(ctx, now, services.From(ctx).WifiMon.DNSRetentionDays)
}
