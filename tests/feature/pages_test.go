package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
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
