// Package sites shows the DNS history: which names each device looked up.
package sites

import (
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type Filters struct {
	Device string `json:"device"`
	Port   string `json:"port"`
	Q      string `json:"q"`
	Days   int    `json:"days"`
}

type Site struct {
	Domain  string `json:"domain"`
	Queries int64  `json:"queries"`
	Devices int64  `json:"devices"`
	Width   int64  `json:"-" db:"-"`
}

type Page struct {
	Filters Filters
	Top     []Site
	Recent  []models.DNSQuery
	Devices []models.Device
	Ports   []string
	Names   map[string]string
	DNS     services.WifiMon
	Total   int64
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	if filters.Days <= 0 || filters.Days > 30 {
		filters.Days = 1
	}

	cfg := services.From(r).WifiMon
	now := date.Now(r)
	l := now.In(cfg.Location)
	from := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, cfg.Location).AddDate(0, 0, 1-filters.Days)
	term := strings.ToLower(strings.TrimSpace(filters.Q))

	top := db.Table("dns_daily").
		Select("domain").
		SelectRaw("sum(queries) as queries, count(distinct client_ip) as devices").
		WhereGe("day", from.Format(time.DateOnly))
	recent := model.Query[models.DNSQuery]().WhereGe("queried_at", from)

	if filters.Device != "" {
		top = top.WhereEq("mac", filters.Device)
		recent = recent.WhereEq("mac", filters.Device)
	}
	if filters.Port != "" {
		top = top.WhereEq("port", filters.Port)
		recent = recent.WhereEq("port", filters.Port)
	}
	if term != "" {
		top = top.WhereLike("domain", "%"+term+"%", false)
		recent = recent.WhereLike("domain", "%"+term+"%", false)
	}

	page := Page{Filters: filters, DNS: cfg, Names: map[string]string{}}
	if page.Top, err = top.GroupBy("domain").OrderByDesc("queries").Limit(50).Get[Site](r); err != nil {
		return web.Fail(err)
	}
	if page.Recent, err = recent.OrderByDesc("queried_at").Limit(200).Get(r); err != nil {
		return web.Fail(err)
	}
	for i, s := range page.Top {
		page.Total += s.Queries
		page.Top[i].Width = s.Queries * 100 / max(page.Top[0].Queries, 1)
	}

	if page.Devices, err = model.Query[models.Device]().WhereIn("mac", db.Table("dns_daily").Select("mac").Distinct()).OrderBy("alias").OrderBy("host_name").Get(r); err != nil {
		return web.Fail(err)
	}
	for _, d := range page.Devices {
		page.Names[d.MAC] = d.Label()
	}
	if page.Ports, err = db.Table("dns_daily").Where("port", "<>", "").Distinct().OrderBy("port").Pluck[string](r, "port"); err != nil {
		return web.Fail(err)
	}

	res := web.View("sites.index", page)
	if r.Header.Get("HX-Request") != "" {
		res = res.Fragment("results")
	}
	return res
}
