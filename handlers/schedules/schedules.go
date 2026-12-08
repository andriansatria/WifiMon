// Package schedules manages the weekly on-windows of the kids SSID.
package schedules

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/router"
)

type Page struct {
	KidsSlot  int
	Decision  actions.Decision
	KidsSSID  router.SSID
	KidsSeen  bool
	Days      []Day
	Holidays  []models.HolidaySetting
	Overrides []models.Override
	Writes    bool
}

type Day struct {
	Number  int64
	Name    string
	Holiday bool
	Windows []models.Schedule
}

func Index(r *web.Request) *web.Response {
	cfg := services.From(r).WifiMon
	page := Page{KidsSlot: cfg.KidsSlot, Writes: cfg.RouterWrite}

	var err error
	if page.Decision, err = actions.CurrentDecision(r); err != nil {
		return web.Fail(err)
	}
	if page.KidsSSID, page.KidsSeen, err = actions.SeenSSID(r, cfg.KidsSlot); err != nil {
		return web.Fail(err)
	}

	in, err := actions.LoadScheduleInputs(r, cfg.KidsSlot)
	if err != nil {
		return web.Fail(err)
	}
	for _, d := range []int64{1, 2, 3, 4, 5, 6, 0} {
		day := Day{Number: d, Name: models.DayName(d), Holiday: in.WeeklyDays[time.Weekday(d)]}
		for _, w := range in.Windows {
			if w.DayOfWeek == d {
				day.Windows = append(day.Windows, w)
			}
		}
		page.Days = append(page.Days, day)
	}

	if page.Holidays, err = model.Query[models.HolidaySetting]().WhereNotNull("date").WhereGe("date", date.Now(r).AddDate(0, 0, -1).Format(time.DateOnly)).OrderBy("date").Get(r); err != nil {
		return web.Fail(err)
	}
	page.Overrides = in.Overrides

	return web.View("schedules.index", page)
}

type WindowForm struct {
	Days     []int64 `json:"days"`
	StartsAt string  `json:"starts_at"`
	EndsAt   string  `json:"ends_at"`
}

func (f *WindowForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Days, rule.Required, rule.Each(rule.Between[int64](0, 6))),
		rule.Field(&f.StartsAt, rule.Required, rule.DateFormat("15:04")),
		rule.Field(&f.EndsAt, rule.Required, rule.DateFormat("15:04")),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[WindowForm]()
	if err != nil {
		return web.Fail(err)
	}

	slot := services.From(r).WifiMon.KidsSlot
	now := date.Now(r)
	rows := make([]db.Values, 0, len(form.Days))
	for _, d := range form.Days {
		rows = append(rows, db.Values{
			"ssid_slot": slot, "day_of_week": d, "starts_at": form.StartsAt, "ends_at": form.EndsAt,
			"enabled": true, "created_at": now, "updated_at": now,
		})
	}
	if err := db.Table("schedules").Insert(r, rows...); err != nil {
		return web.Fail(err)
	}
	actions.Log(r, "info", "jadwal", "Jadwal nyala %s–%s ditambahkan (%d hari)", form.StartsAt, form.EndsAt, len(form.Days))

	return web.RedirectRoute("schedules.index").With("status", "Jadwal ditambahkan.")
}

func Destroy(r *web.Request) *web.Response {
	schedule, err := model.Find[models.Schedule](r, r.PathValue("schedule"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &schedule); err != nil {
		return web.Fail(err)
	}
	actions.Log(r, "info", "jadwal", "Jadwal %s %s–%s dihapus", models.DayName(schedule.DayOfWeek), schedule.StartsAt, schedule.EndsAt)

	return web.RedirectRoute("schedules.index").With("status", "Jadwal dihapus.")
}
