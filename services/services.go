// Package services builds the long-lived objects shared by the web server and the agent
// (settings from .env, the modem queue, the DNS buffer); read them with From(ctx).
package services

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/models"
	"app/support/dnslog"
	"app/support/router"
)

// Services are the application's shared objects, built once per process by New.
type Services struct {
	WifiMon WifiMon
	Router  *router.Queue
	DNS     *dnslog.Buffer
}

// WifiMon holds the monitor's own settings, read from the environment.
type WifiMon struct {
	Location        *time.Location
	RouterWrite     bool
	KidsSlot        int
	TrafficInterval time.Duration
	DeviceInterval  time.Duration
	BlockSlots      []int

	DNSEnabled       bool
	DNSListen        string
	DNSUpstreams     []string
	DNSRetentionDays int

	// DNS answer cache (DNS_CACHE_*); DNSCacheSize 0 turns it off.
	DNSCacheSize   int
	DNSCacheMinTTL time.Duration
	DNSCacheMaxTTL time.Duration
	DNSCacheNegTTL time.Duration

	// TrustedHosts are extra hosts the web server answers for besides APP_URL (APP_TRUSTED_HOSTS).
	TrustedHosts []string
}

// New reads the WifiMon settings from the environment and builds the modem queue
// (Huawei, or Fake when ROUTER_DRIVER=fake) and the DNS buffer.
func New(env *config.Env, app *laravel.App) Services {
	loc, err := time.LoadLocation(env.String("WIFIMON_TIMEZONE", "Asia/Jakarta"))
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}

	cfg := WifiMon{
		Location:         loc,
		RouterWrite:      env.Bool("WIFIMON_ROUTER_WRITE", false),
		TrustedHosts:     env.List("APP_TRUSTED_HOSTS"),
		KidsSlot:         env.Int("WIFIMON_KIDS_SSID_SLOT", 2),
		TrafficInterval:  time.Duration(env.Int("WIFIMON_TRAFFIC_INTERVAL", 45)) * time.Second,
		DeviceInterval:   time.Duration(env.Int("WIFIMON_DEVICE_INTERVAL", 90)) * time.Second,
		BlockSlots:       slots(env.String("WIFIMON_BLOCK_SSID_SLOTS", "1,2,5")),
		DNSEnabled:       env.Bool("DNS_ENABLED", true),
		DNSListen:        env.String("DNS_LISTEN", "127.0.0.1:15353"),
		DNSUpstreams:     dnslog.ParseUpstreams(env.String("DNS_UPSTREAM", "192.168.100.1:53")),
		DNSRetentionDays: env.Int("DNS_RETENTION_DAYS", 30),
		DNSCacheSize:     env.Int("DNS_CACHE_SIZE", 5000),
		DNSCacheMinTTL:   time.Duration(env.Int("DNS_CACHE_MIN_TTL", 10)) * time.Second,
		DNSCacheMaxTTL:   time.Duration(env.Int("DNS_CACHE_MAX_TTL", 3600)) * time.Second,
		DNSCacheNegTTL:   time.Duration(env.Int("DNS_CACHE_NEG_TTL", 30)) * time.Second,
	}

	models.SSIDNames = ssidNames(env.String("WIFIMON_SSID_NAMES", ""))

	var driver router.Driver
	switch env.String("ROUTER_DRIVER", "huawei") {
	case "fake":
		driver = router.NewFake()
	default:
		user, pass := routerCredentials(env.String("ROUTER_USER", ""), env.String("ROUTER_PASS", ""), env.String("ROUTER_CREDENTIALS_FILE", ""))
		driver = router.NewHuawei(
			env.String("ROUTER_URL", "https://192.168.100.1:80"),
			user,
			pass,
			cfg.BlockSlots,
		)
	}

	return Services{
		WifiMon: cfg,
		Router:  router.NewQueue(driver, cfg.RouterWrite, time.Duration(env.Int("ROUTER_BUSY_BACKOFF", 180))*time.Second),
		DNS:     dnslog.NewBuffer(20000),
	}
}

// From returns the services carried by ctx (a request or a tick context).
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// ssidNames parses "1=Home,2=Home-kids".
func ssidNames(s string) map[int]string {
	names := map[int]string{}
	for _, p := range strings.Split(s, ",") {
		slot, name, ok := strings.Cut(strings.TrimSpace(p), "=")
		if n, err := strconv.Atoi(slot); ok && err == nil {
			names[n] = name
		}
	}
	return names
}

func slots(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// routerCredentials falls back to a KEY=value file when the variables are unset, so a
// Windows service (which does not see the user's environment) can still log in.
func routerCredentials(user, pass, file string) (string, string) {
	if (user != "" && pass != "") || file == "" {
		return user, pass
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return user, pass
	}
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "ROUTER_USER":
			if user == "" {
				user = strings.TrimSpace(value)
			}
		case "ROUTER_PASS":
			if pass == "" {
				pass = strings.TrimSpace(value)
			}
		}
	}
	return user, pass
}
