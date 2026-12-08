// Package devicehistory deletes the recorded site history of one device.
package devicehistory

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Destroy(r *web.Request) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}
	for _, table := range []string{"dns_queries", "dns_daily"} {
		if _, err := db.Table(table).WhereEq("mac", device.MAC).Delete(r); err != nil {
			return web.Fail(err)
		}
	}
	return web.RedirectRoute("devices.show", "device", device.ID).With("status", "Riwayat situs perangkat ini dihapus.")
}
