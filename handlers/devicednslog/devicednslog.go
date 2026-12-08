// Package devicednslog switches site-history logging off (Store) or back on (Destroy) for one device.
package devicednslog

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Store(r *web.Request) *web.Response {
	return set(r, true, "Situs dari perangkat ini tidak dicatat lagi. Riwayat lama tetap ada sampai dihapus.")
}

func Destroy(r *web.Request) *web.Response {
	return set(r, false, "Situs dari perangkat ini dicatat lagi.")
}

func set(r *web.Request, excluded bool, status string) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &device, db.Values{"dns_log_excluded": excluded}); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("devices.show", "device", device.ID).With("status", status)
}
