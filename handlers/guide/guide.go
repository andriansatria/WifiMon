// Package guide serves the public how-to page for family members on the home Wi-Fi.
// It shows only static help and the kids' schedule; no devices, sites or credentials.
package guide

import (
	"strings"
	"time"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

type Page struct {
	KidsSlot int
	Decision actions.Decision
	Days     []Day
}

type Day struct {
	Name  string
	Hours string
	On    bool
}

func Show(r *web.Request) *web.Response {
	cfg := services.From(r).WifiMon
	page := Page{KidsSlot: cfg.KidsSlot}

	var err error
	if page.Decision, err = actions.CurrentDecision(r); err != nil {
		return web.Fail(err)
	}

	in, err := actions.LoadScheduleInputs(r, cfg.KidsSlot)
	if err != nil {
		return web.Fail(err)
	}
	for _, d := range []int64{1, 2, 3, 4, 5, 6, 0} {
		day := Day{Name: models.DayName(d)}
		var windows []string
		for _, w := range in.Windows {
			if w.Enabled && w.DayOfWeek == d {
				windows = append(windows, w.StartsAt+"–"+w.EndsAt)
			}
		}
		switch {
		case in.WeeklyDays[time.Weekday(d)]:
			day.Hours, day.On = "Nyala seharian (libur)", true
		case len(windows) == 0:
			day.Hours, day.On = "Nyala seharian", true
		default:
			day.Hours = "Nyala " + strings.Join(windows, ", ")
		}
		page.Days = append(page.Days, day)
	}

	return web.View("guide", page)
}
