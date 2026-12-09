// Package sessions signs users in and out.
package sessions

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Max(255)),
		rule.Field(&f.Password, rule.Required),
	)
}

func Create(r *web.Request) *web.Response {
	return web.View("auth.login", nil)
}

// Failed logins are limited per account and device, and per account overall, because anyone on
// the home Wi-Fi (including the kids' SSID) can reach the login page.
var (
	perDevice  = rate.PerMinute(5)
	perAccount = rate.PerHour(30)
)

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}

	deviceKey := "login:" + form.Email + "|" + r.IP()
	accountKey := "login:" + form.Email
	for _, c := range []struct {
		key   string
		limit rate.Limit
	}{{deviceKey, perDevice}, {accountKey, perAccount}} {
		if _, err := rate.Check(r, c.key, c.limit); err != nil {
			if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
				return web.Fail(tooMany.On("email", "Terlalu banyak percobaan login. Coba lagi nanti."))
			}
			return web.Fail(err)
		}
	}

	if err := auth.Attempt(r, form.Email, form.Password, form.Remember); err != nil {
		_ = rate.Hit(r, deviceKey, perDevice)
		_ = rate.Hit(r, accountKey, perAccount)
		actions.Log(r, "warn", "login", "Login gagal untuk %q dari %s", form.Email, r.IP())
		return web.Fail(err)
	}

	_ = rate.Clear(r, deviceKey)
	_ = rate.Clear(r, accountKey)
	return auth.RedirectIntendedRoute("dashboard")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("login")
}
