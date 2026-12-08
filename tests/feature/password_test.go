package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestUsersCanChangeTheirPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/akun/password").AssertOK().AssertSee("Ganti password")

	client.ActingAs(&user).Post("/akun/password", url.Values{
		"_method":               {"PUT"},
		"current_password":      {"password"},
		"password":              {"rahasia-baru-123"},
		"password_confirmation": {"rahasia-baru-123"},
	}).AssertRedirect("/akun/password")

	fresh, err := model.Find[models.User](client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hash.Check("rahasia-baru-123", fresh.Password) {
		t.Fatal("password was not changed")
	}
}

func TestPasswordChangeRequiresTheCurrentPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).From("/akun/password").Post("/akun/password", url.Values{
		"_method":               {"PUT"},
		"current_password":      {"salah-sekali"},
		"password":              {"rahasia-baru-123"},
		"password_confirmation": {"rahasia-baru-123"},
	}).AssertRedirectBackWithErrors("current_password")

	fresh, err := model.Find[models.User](client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hash.Check("password", fresh.Password) {
		t.Fatal("password changed despite a wrong current password")
	}
}

func TestGuestsCannotOpenThePasswordPage(t *testing.T) {
	client := tests.New(t)

	client.Get("/akun/password").AssertRedirect("/login")
}
