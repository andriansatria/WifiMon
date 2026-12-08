package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":                "testing",
			"APP_DEBUG":              "true",
			"BCRYPT_ROUNDS":          "4",
			"BROADCAST_CONNECTION":   "discard",
			"CACHE_STORE":            "memory",
			"FEATURE_STORE":          "memory",
			"INERTIA_SSR":            "false",
			"MAIL_MAILER":            "log",
			"OTEL_SDK_DISABLED":      "true",
			"QUEUE_CONNECTION":       "sync",
			"SEARCH_ENGINE":          "database",
			"SESSION_DRIVER":         "memory",
			"SMS_SENDER":             "log",
			"WORKFLOW_STORE":         "memory",
			"ROUTER_DRIVER":          "fake",
			"WIFIMON_ROUTER_WRITE":   "false",
			"DNS_ENABLED":            "false",
			"WIFIMON_TIMEZONE":       "Asia/Jakarta",
			"WIFIMON_KIDS_SSID_SLOT": "2",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
