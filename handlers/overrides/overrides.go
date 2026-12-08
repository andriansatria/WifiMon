// Package overrides forces the kids SSID on or off for a while, ahead of the schedule.
package overrides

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
)

type OverrideForm struct {
	State   string  `json:"state"`
	Minutes int64   `json:"minutes"`
	Note    *string `json:"note"`
}

func (f *OverrideForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.State, rule.Required, rule.In("on", "off")),
		rule.Field(&f.Minutes, rule.Required, rule.Between[int64](-1, 7*24*60)),
		rule.Field(&f.Note, rule.Max(120)),
	)
}

// Store forces the kids SSID on or off; Minutes = -1 means until the end of today.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[OverrideForm]()
	if err != nil {
		return web.Fail(err)
	}

	cfg := services.From(r).WifiMon
	now := date.Now(r)
	ends := now.Add(time.Duration(form.Minutes) * time.Minute)
	if form.Minutes <= 0 {
		l := now.In(cfg.Location)
		ends = time.Date(l.Year(), l.Month(), l.Day(), 23, 59, 59, 0, cfg.Location)
	}

	if _, err := db.Table("overrides").WhereEq("ssid_slot", cfg.KidsSlot).WhereNull("cancelled_at").WhereGt("ends_at", now).Update(r, db.Values{"cancelled_at": now}); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	o := models.Override{
		SSIDSlot: int64(cfg.KidsSlot),
		Enabled:  form.State == "on",
		StartsAt: now,
		EndsAt:   ends,
		Note:     form.Note,
		UserID:   &user.ID,
	}
	if err := model.Create(r, &o); err != nil {
		return web.Fail(err)
	}

	state := "MATI"
	if o.Enabled {
		state = "NYALA"
	}
	actions.Log(r, "info", "jadwal", "Override manual %s: %s sampai %s", models.SlotLabel(cfg.KidsSlot), state, ends.In(cfg.Location).Format("02 Jan 15:04"))
	if err := actions.Reconcile(r); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Override disimpan. Diterapkan pada siklus agent berikutnya.")
}

func Destroy(r *web.Request) *web.Response {
	o, err := model.Find[models.Override](r, r.PathValue("override"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &o, db.Values{"cancelled_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	actions.Log(r, "info", "jadwal", "Override manual dibatalkan")
	if err := actions.Reconcile(r); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Override dibatalkan, kembali ke jadwal.")
}
