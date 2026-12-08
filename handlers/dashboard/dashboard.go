// Package dashboard is the home page: kids SSID state, agent health and a device summary.
package dashboard

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/charts"
	"app/support/router"
)

type Page struct {
	KidsSlot      int
	Decision      actions.Decision
	KidsSSID      router.SSID
	KidsSeen      bool
	Router        actions.RouterStatus
	Writes        bool
	Online        int
	OnlineKids    int
	TotalDevices  int
	Wan           models.TrafficSample
	HasWan        bool
	Usage         []Usage
	Chart         charts.Spec
	Activity      []models.ActivityLog
	TopSites      []Site
	DNSListen     string
	PendingAction *models.ControlAction
}

type Usage struct {
	Source string `json:"source"`
	Down   int64  `json:"down"`
	Up     int64  `json:"up"`
}

type Site struct {
	Domain  string `json:"domain"`
	Queries int64  `json:"queries"`
	Devices int64  `json:"devices"`
}

func Show(r *web.Request) *web.Response {
	page, err := load(r)
	if err != nil {
		return web.Fail(err)
	}

	res := web.View("dashboard", page)
	if r.Header.Get("HX-Request") != "" {
		res = res.Fragment("live")
	}
	return res
}

func load(r *web.Request) (Page, error) {
	svc := services.From(r)
	cfg := svc.WifiMon
	now := date.Now(r)
	page := Page{KidsSlot: cfg.KidsSlot, Writes: cfg.RouterWrite, DNSListen: cfg.DNSListen}

	var err error
	if page.Decision, err = actions.CurrentDecision(r); err != nil {
		return page, err
	}
	if page.KidsSSID, page.KidsSeen, err = actions.SeenSSID(r, cfg.KidsSlot); err != nil {
		return page, err
	}
	if err = actions.Setting(r, "router.status", &page.Router); err != nil {
		return page, err
	}

	if page.TotalDevices, err = db.Table("devices").Count(r); err != nil {
		return page, err
	}
	if page.Online, err = db.Table("devices").WhereEq("online", true).Count(r); err != nil {
		return page, err
	}
	if page.OnlineKids, err = db.Table("devices").WhereEq("online", true).WhereEq("port", models.PortName(cfg.KidsSlot)).Count(r); err != nil {
		return page, err
	}

	wan, err := model.Query[models.TrafficSample]().WhereEq("source", "wan").WhereGt("interval_seconds", 0).OrderByDesc("sampled_at").First(r)
	if err == nil && now.Sub(wan.SampledAt) < 5*time.Minute {
		page.Wan, page.HasWan = wan, true
	} else if err != nil && !db.IsNotFound(err) {
		return page, err
	}

	midnight := startOfDay(now, cfg.Location)
	page.Usage, err = db.Table("traffic_samples").
		Select("source").
		SelectRaw("coalesce(sum(down_bytes), 0) as down, coalesce(sum(up_bytes), 0) as up").
		WhereGe("sampled_at", midnight).
		GroupBy("source").
		OrderBy("source").
		Get[Usage](r)
	if err != nil {
		return page, err
	}

	samples, err := model.Query[models.TrafficSample]().
		WhereEq("source", "wan").
		WhereGe("sampled_at", now.Add(-time.Hour)).
		WhereGt("interval_seconds", 0).
		OrderBy("sampled_at").
		Get(r)
	if err != nil {
		return page, err
	}
	page.Chart = charts.FromSamples(samples, cfg.Location, "15:04")

	if page.Activity, err = model.Query[models.ActivityLog]().OrderByDesc("id").Limit(6).Get(r); err != nil {
		return page, err
	}

	page.TopSites, err = db.Table("dns_daily").
		Select("domain").
		SelectRaw("sum(queries) as queries, count(distinct client_ip) as devices").
		WhereEq("day", now.In(cfg.Location).Format(time.DateOnly)).
		GroupBy("domain").
		OrderByDesc("queries").
		Limit(8).
		Get[Site](r)
	if err != nil {
		return page, err
	}

	pending, err := model.Query[models.ControlAction]().OrderByDesc("id").First(r)
	if err == nil {
		page.PendingAction = &pending
	} else if !db.IsNotFound(err) {
		return page, err
	}

	return page, nil
}

func startOfDay(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}
