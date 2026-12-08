// Package bandwidth shows WAN and per-SSID traffic charts.
package bandwidth

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/charts"
)

type Filters struct {
	Range string `json:"range"`
}

type Panel struct {
	Source string
	Label  string
	Chart  charts.Spec
	Down   int64
	Up     int64
	Peak   float64
}

type Page struct {
	Range  string
	Ranges []Option
	Panels []Panel
	Hourly bool
}

type Option struct {
	Value string
	Label string
}

var ranges = []Option{{"1h", "1 jam"}, {"6h", "6 jam"}, {"24h", "24 jam"}, {"7d", "7 hari"}}

var sources = []string{"wan", "ssid1", "ssid2", "ssid5"}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	page := Page{Range: filters.Range, Ranges: ranges}
	window := map[string]time.Duration{"1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour}
	span, ok := window[page.Range]
	if !ok {
		page.Range, span = "1h", time.Hour
	}
	page.Hourly = span > 6*time.Hour

	loc := services.From(r).WifiMon.Location
	since := date.Now(r).Add(-span)

	for _, src := range sources {
		panel := Panel{Source: src, Label: models.SourceLabel(src)}

		if page.Hourly {
			rows, err := model.Query[models.TrafficHourly]().WhereEq("source", src).WhereGe("hour", since.Truncate(time.Hour)).OrderBy("hour").Get(r)
			if err != nil {
				return web.Fail(err)
			}
			layout := "15:04"
			if span > 24*time.Hour {
				layout = "02/01 15h"
			}
			panel.Chart = charts.FromHourly(rows, loc, layout)
			for _, h := range rows {
				panel.Down += h.DownBytes
				panel.Up += h.UpBytes
				panel.Peak = max(panel.Peak, h.MaxDownBps)
			}
		} else {
			rows, err := model.Query[models.TrafficSample]().WhereEq("source", src).WhereGe("sampled_at", since).WhereGt("interval_seconds", 0).OrderBy("sampled_at").Get(r)
			if err != nil {
				return web.Fail(err)
			}
			panel.Chart = charts.FromSamples(rows, loc, "15:04")
			for _, s := range rows {
				panel.Down += s.DownBytes
				panel.Up += s.UpBytes
				panel.Peak = max(panel.Peak, s.DownBps)
			}
		}

		page.Panels = append(page.Panels, panel)
	}

	return web.View("bandwidth.index", page)
}
