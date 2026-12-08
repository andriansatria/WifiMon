// Package deviceblocks queues blocking and unblocking a device's MAC on the modem.
package deviceblocks

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	return queue(r, models.ActionBlock, "Permintaan blokir dicatat.")
}

func Destroy(r *web.Request) *web.Response {
	return queue(r, models.ActionUnblock, "Permintaan buka blokir dicatat.")
}

func queue(r *web.Request, kind, status string) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	reason := "Manual dari halaman perangkat (" + device.Label() + ")"
	if err := actions.QueueAction(r, kind, device.MAC, "manual", reason, &user.ID); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("devices.show", "device", device.ID).With("status", status)
}
