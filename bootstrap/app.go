// Package bootstrap wires the application together: routes, middleware, views,
// database, commands, ticks and services.
package bootstrap

import (
	"context"
	"html/template"
	"net/url"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/middleware"
	"go.laravel.com/session"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/viewfuncs"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(web.MiddlewareFunc(sharePath))
			// .env is only exported after the middleware is built, so extra hosts are read per request.
			for i, mw := range m.Global {
				if _, ok := mw.(middleware.TrustHosts); ok {
					m.Global[i] = web.MiddlewareFunc(trustHosts)
				}
			}
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return viewfuncs.Funcs(func() *services.WifiMon { return &services.From(ctx).WifiMon })
		},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Ticks:     commands.Ticks,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),

		Errors: web.Errors{Respond: pageExpired},
	}
}

// ExpiredMessage is flashed when a form is sent with a stale CSRF token.
const ExpiredMessage = "Sesi kedaluwarsa, silakan coba lagi."

// pageExpired turns the 419 "Page Expired" page of a plain form post into a redirect with a notice:
// to the login page for guests (a login tab left open past the session lifetime), back otherwise.
// JSON, AJAX and htmx requests keep the 419.
func pageExpired(r *web.Request, res *web.Response, err error) *web.Response {
	if res.Status != 419 || r.ExpectsJSON() || r.IsJSON() || r.IsAJAX() || r.Header.Get("HX-Request") != "" || !r.HasSession() {
		return res
	}
	if r.URL.Path == "/login" || !r.Session().Has(session.UserIDKey) {
		return web.Redirect("/login").With("status", ExpiredMessage)
	}
	return web.Back().With("status", ExpiredMessage)
}

func sharePath(r *web.Request, next web.Next) *web.Response {
	return next(view.Share(r, "path", r.URL.Path))
}

// trustHosts is the framework's host check, extended with APP_TRUSTED_HOSTS (e.g. the Tailscale name).
func trustHosts(r *web.Request, next web.Next) *web.Response {
	extra := services.From(r).WifiMon.TrustedHosts
	if len(extra) == 0 {
		return middleware.TrustHosts{}.Handle(r, next)
	}
	hosts := append(slices.Clone(extra), appHost(config.From(r).App.URL))
	return middleware.TrustHosts{Hosts: hosts}.Handle(r, next)
}

func appHost(appURL string) string {
	u, err := url.Parse(appURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
