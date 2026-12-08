// Package routes maps URLs to handlers.
package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/activity"
	"app/handlers/bandwidth"
	"app/handlers/dashboard"
	"app/handlers/deviceblocks"
	"app/handlers/devicednslog"
	"app/handlers/devicehistory"
	"app/handlers/devices"
	"app/handlers/guide"
	"app/handlers/holidays"
	"app/handlers/overrides"
	"app/handlers/passwords"
	"app/handlers/schedules"
	"app/handlers/sessions"
	"app/handlers/sites"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/panduan", guide.Show).Name("guide")

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy).Name("logout")

		route.Get("/", dashboard.Show).Name("dashboard")

		route.Get("/perangkat", devices.Index).Name("devices.index")
		route.Get("/perangkat/{device}", devices.Show).Name("devices.show")
		route.Put("/perangkat/{device}", devices.Update).Name("devices.update")
		route.Post("/perangkat/{device}/blokir", deviceblocks.Store).Name("deviceblocks.store")
		route.Delete("/perangkat/{device}/blokir", deviceblocks.Destroy).Name("deviceblocks.destroy")
		route.Post("/perangkat/{device}/abaikan-situs", devicednslog.Store).Name("devicednslog.store")
		route.Delete("/perangkat/{device}/abaikan-situs", devicednslog.Destroy).Name("devicednslog.destroy")
		route.Delete("/perangkat/{device}/riwayat-situs", devicehistory.Destroy).Name("devicehistory.destroy")

		route.Get("/jadwal", schedules.Index).Name("schedules.index")
		route.Post("/jadwal", schedules.Store).Name("schedules.store")
		route.Delete("/jadwal/{schedule}", schedules.Destroy).Name("schedules.destroy")
		route.Put("/jadwal/libur", holidays.Update).Name("holidays.update")
		route.Post("/jadwal/libur", holidays.Store).Name("holidays.store")
		route.Delete("/jadwal/libur/{holiday}", holidays.Destroy).Name("holidays.destroy")
		route.Post("/override", overrides.Store).Name("overrides.store")
		route.Delete("/override/{override}", overrides.Destroy).Name("overrides.destroy")

		route.Get("/bandwidth", bandwidth.Index).Name("bandwidth.index")
		route.Get("/situs", sites.Index).Name("sites.index")
		route.Get("/log", activity.Index).Name("activity.index")

		route.Get("/akun/password", passwords.Edit).Name("password.edit")
		route.Put("/akun/password", passwords.Update).Name("password.update")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
