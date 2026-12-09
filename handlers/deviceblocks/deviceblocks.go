// Package deviceblocks queues blocking and unblocking a device's MAC on the modem,
// either until it is unblocked or for a few minutes.
package deviceblocks

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// BlockForm picks the block length; Minutes = 0 blocks until it is lifted by hand.
type BlockForm struct {
	Minutes int `json:"minutes"`
}

func (f *BlockForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Minutes, rule.In(0, 5, 30, 60)),
	)
}

func Store(r *web.Request) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[BlockForm]()
	if err != nil {
		return web.Fail(err)
	}

	// A timer must never lift a block someone set to last; changing it needs an explicit unblock first.
	if form.Minutes > 0 && device.Blocked && device.BlockedUntil == nil {
		return web.RedirectRoute("devices.show", "device", device.ID).With("status", "Perangkat sudah diblokir tanpa batas waktu. Buka blokir dulu bila ingin blokir sementara.")
	}

	user := models.CurrentUser(r)
	if err := actions.BlockDevice(r, device, form.Minutes, &user.ID); err != nil {
		return web.Fail(err)
	}

	status := "Permintaan blokir dicatat."
	if form.Minutes > 0 {
		status = "Blokir sementara dicatat. Dibuka otomatis setelah waktunya habis."
	}
	return web.RedirectRoute("devices.show", "device", device.ID).With("status", status)
}

func Destroy(r *web.Request) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if err := actions.UnblockDevice(r, device, "manual", &user.ID); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("devices.show", "device", device.ID).With("status", "Permintaan buka blokir dicatat.")
}
