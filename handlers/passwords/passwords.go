// Package passwords lets a signed-in user change their own password.
package passwords

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type UpdatePassword struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (UpdatePassword) Authorize(r *web.Request) error {
	return auth.Authenticated(r)
}

func (f *UpdatePassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword,
			rule.Required.Message("Isi password lama."),
			auth.CurrentPassword.Message("Password lama salah."),
		),
		rule.Field(&f.Password,
			rule.Required.Message("Isi password baru."),
			rule.Min(8).Message("Password baru minimal :min karakter."),
			hash.Password,
			rule.Confirmed.Message("Konfirmasi password baru tidak sama."),
		),
	)
}

func Edit(r *web.Request) *web.Response {
	return web.View("account.password", nil)
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UpdatePassword]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("password.edit").
		With("status", "Password berhasil diganti. Sesi di perangkat lain otomatis keluar.")
}
