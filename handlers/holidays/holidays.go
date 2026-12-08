// Package holidays manages weekly days off and holiday dates (kids SSID on all day).
package holidays

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type WeeklyForm struct {
	Days []int64 `json:"days"`
}

func (f *WeeklyForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Days, rule.Each(rule.Between[int64](0, 6))))
}

// Update replaces the weekly holidays (days the kids SSID stays on all day).
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[WeeklyForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := db.Table("holiday_settings").WhereNotNull("day_of_week").Delete(ctx); err != nil {
			return err
		}
		if len(form.Days) == 0 {
			return nil
		}
		now := date.Now(ctx)
		rows := make([]db.Values, 0, len(form.Days))
		for _, d := range form.Days {
			rows = append(rows, db.Values{"day_of_week": d, "label": models.DayName(d), "created_at": now, "updated_at": now})
		}
		return db.Table("holiday_settings").Insert(ctx, rows...)
	})
	if err != nil {
		return web.Fail(err)
	}

	names := make([]string, 0, len(form.Days))
	for _, d := range form.Days {
		names = append(names, models.DayName(d))
	}
	actions.Log(r, "info", "jadwal", "Libur mingguan diubah: %s", strings.Join(names, ", "))

	return web.RedirectRoute("schedules.index").With("status", "Hari libur mingguan disimpan.")
}

type DateForm struct {
	Date  string  `json:"date"`
	Label *string `json:"label"`
}

func (f *DateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Date, rule.Required, rule.DateFormat(time.DateOnly)),
		rule.Field(&f.Label, rule.Max(60)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[DateForm]()
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r)
	err = db.Table("holiday_settings").Insert(r, db.Values{"date": form.Date, "label": form.Label, "created_at": now, "updated_at": now})
	if err != nil {
		return web.Fail(err)
	}
	actions.Log(r, "info", "jadwal", "Tanggal libur %s ditambahkan", form.Date)

	return web.RedirectRoute("schedules.index").With("status", "Tanggal libur ditambahkan.")
}

func Destroy(r *web.Request) *web.Response {
	holiday, err := model.Find[models.HolidaySetting](r, r.PathValue("holiday"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &holiday); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("schedules.index").With("status", "Tanggal libur dihapus.")
}
