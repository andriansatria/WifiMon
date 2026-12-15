package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/bootstrap"
	"app/database/factories"
	"app/models"
	"app/support/dnslog"
	"app/tests"
)

func TestGuestsAreSentToLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
	client.Get("/login").AssertOK().AssertSee("Masuk")
}

func TestUsersCanLogIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirect("/")
}

// Plain HTTP sends no Sec-Fetch-Site, so a login tab left open past the session lifetime posts a stale token.
func TestAStaleLoginFormRedirectsToLoginWithANotice(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	browser := client.WithHeader("Sec-Fetch-Site", "")

	for _, token := range []string{"", "stale-token"} {
		browser.From("/login").Post("/login", url.Values{"_token": {token}, "email": {user.Email}, "password": {"password"}}).
			AssertRedirect("/login").AssertSee(bootstrap.ExpiredMessage).AssertGuest()
	}
	client.Get("/login").AssertSee(`http-equiv="refresh" content="7000"`)
}

func TestAStaleTokenKeeps419ForJSONAndHtmx(t *testing.T) {
	client := tests.New(t)
	browser := client.WithHeader("Sec-Fetch-Site", "")

	browser.WithHeader("Accept", "application/json").Post("/login", url.Values{"_token": {"stale"}}).AssertStatus(419)
	browser.WithHeader("HX-Request", "true").Post("/login", url.Values{"_token": {"stale"}}).AssertStatus(419)
}

func TestAStaleTokenSendsASignedInUserBack(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirect("/")

	client.WithHeader("Sec-Fetch-Site", "").From("/jadwal").Post("/override", url.Values{"_token": {"stale"}}).
		AssertRedirect("/jadwal").AssertSee(bootstrap.ExpiredMessage).AssertAuthenticated()
}

func TestEveryPageRendersForASignedInUser(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	for _, path := range []string{"/", "/perangkat", "/jadwal", "/bandwidth", "/bandwidth?range=7d", "/situs", "/situs?days=7", "/log"} {
		client.ActingAs(&user).Get(path).AssertOK()
	}
}

func TestDevicesCanBeGivenAnAliasAndGroup(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	device := createDevice(t, client.Context(), "02:00:00:00:00:01", "192.0.2.10", "SSID2")

	client.ActingAs(&user).Get("/perangkat/" + itoa(device.ID)).AssertOK()

	client.ActingAs(&user).
		Post("/perangkat/"+itoa(device.ID), url.Values{"_method": {"PUT"}, "alias": {"HP Kakak"}, "group": {"Anak"}}).
		AssertRedirect("/perangkat/" + itoa(device.ID))

	client.AssertDatabaseHas("devices", db.Values{"id": device.ID, "alias": "HP Kakak"})
	client.AssertDatabaseHas("device_groups", db.Values{"name": "Anak"})
	client.ActingAs(&user).Get("/perangkat").AssertSee("HP Kakak")
}

func TestBlockingADeviceOnlyQueuesAnAction(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	device := createDevice(t, client.Context(), "02:00:00:00:00:09", "192.0.2.30", "SSID1")

	client.ActingAs(&user).Post("/perangkat/"+itoa(device.ID)+"/blokir", url.Values{}).AssertRedirect("/perangkat/" + itoa(device.ID))

	client.AssertDatabaseHas("control_actions", db.Values{"kind": models.ActionBlock, "target": device.MAC, "status": models.StatusPending})
	client.AssertDatabaseHas("devices", db.Values{"id": device.ID, "blocked": false})
}

func TestExcludedDevicesAreNotLoggedAndHistoryCanBeDeleted(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)
	device := createDevice(t, ctx, "02:00:00:00:00:21", "192.0.2.21", "SSID1")
	other := createDevice(t, ctx, "02:00:00:00:00:22", "192.0.2.22", "SSID1")
	path := "/perangkat/" + itoa(device.ID)

	if err := actions.SaveDNSQueries(ctx, []dnslog.Query{{At: time.Now(), ClientIP: "192.0.2.21", Domain: "before.example", Type: "A"}}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Post(path+"/abaikan-situs", url.Values{}).AssertRedirect(path)
	client.AssertDatabaseHas("devices", db.Values{"id": device.ID, "dns_log_excluded": true})
	client.ActingAs(&user).Get("/perangkat").AssertSee("Tak dicatat")
	client.ActingAs(&user).Get(path).AssertOK().AssertSee("Catat lagi")

	err := actions.SaveDNSQueries(ctx, []dnslog.Query{
		{At: time.Now(), ClientIP: "192.0.2.21", Domain: "hidden.example", Type: "A"},
		{At: time.Now(), ClientIP: "192.0.2.22", Domain: "kept.example", Type: "A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("dns_queries", db.Values{"domain": "hidden.example"})
	client.AssertDatabaseHas("dns_queries", db.Values{"domain": "kept.example", "mac": other.MAC})
	client.AssertDatabaseHas("dns_queries", db.Values{"domain": "before.example", "mac": device.MAC})

	client.ActingAs(&user).Post(path+"/riwayat-situs", url.Values{"_method": {"DELETE"}}).AssertRedirect(path)
	client.AssertDatabaseMissing("dns_queries", db.Values{"mac": device.MAC})
	client.AssertDatabaseHas("dns_queries", db.Values{"mac": other.MAC})

	client.ActingAs(&user).Post(path+"/abaikan-situs", url.Values{"_method": {"DELETE"}}).AssertRedirect(path)
	client.AssertDatabaseHas("devices", db.Values{"id": device.ID, "dns_log_excluded": false})
}

func TestUsersCanLogInWithAUsername(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	if _, err := db.Table("users").WhereEq("id", user.ID).Update(client.Context(), db.Values{"email": "ibu"}); err != nil {
		t.Fatal(err)
	}

	client.Post("/login", url.Values{"email": {"IBU"}, "password": {"password"}}).AssertRedirect("/")
}

func TestGuestsCanReadTheGuideWithoutPrivateData(t *testing.T) {
	client := tests.New(t)
	alias := "Tablet Rahasia"
	device := createDevice(t, client.Context(), "02:00:00:00:00:31", "192.0.2.31", "SSID2")
	if _, err := db.Table("devices").WhereEq("id", device.ID).Update(client.Context(), db.Values{"alias": alias}); err != nil {
		t.Fatal(err)
	}

	client.Get("/panduan").AssertOK().AssertSee("Panduan singkat").AssertSee("Jadwal mingguan").AssertDontSee(alias).AssertDontSee(device.MAC)
	client.Get("/login").AssertSee("/panduan")
}

func TestRepeatedFailedLoginsAreThrottledAndLogged(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	for range 5 {
		client.From("/login").Post("/login", url.Values{"email": {user.Email}, "password": {"salah"}}).AssertRedirectBackWithErrors("email")
	}
	client.AssertDatabaseHas("activity_logs", db.Values{"category": "login", "level": "warn"})

	// Even the right password is refused while the limit lasts.
	client.From("/login").Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirectBackWithErrors("email")

	client.Travel(2 * time.Minute)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirect("/")
}
