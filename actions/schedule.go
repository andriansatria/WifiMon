package actions

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/router"
)

// Decision is what an SSID should be right now, and why.
type Decision struct {
	Enabled  bool
	Reason   string
	Override *models.Override
}

// ScheduleInputs is everything the decision depends on.
type ScheduleInputs struct {
	Windows    []models.Schedule
	WeeklyDays map[time.Weekday]bool
	Dates      map[string]string
	Overrides  []models.Override
}

// Decide applies the priority order: manual override, holiday (ON all day),
// weekday ON windows, then ON by default when no window is set for the day.
func Decide(now time.Time, loc *time.Location, in ScheduleInputs) Decision {
	for i := range in.Overrides {
		o := in.Overrides[i]
		if o.CancelledAt == nil && !now.Before(o.StartsAt) && now.Before(o.EndsAt) {
			state := "MATI"
			if o.Enabled {
				state = "NYALA"
			}
			return Decision{
				Enabled:  o.Enabled,
				Reason:   fmt.Sprintf("Override manual: %s sampai %s", state, o.EndsAt.In(loc).Format("02 Jan 15:04")),
				Override: &o,
			}
		}
	}

	local := now.In(loc)
	if label, ok := in.Dates[local.Format(time.DateOnly)]; ok {
		return Decision{Enabled: true, Reason: "Hari libur (" + label + "): nyala seharian"}
	}
	if in.WeeklyDays[local.Weekday()] {
		return Decision{Enabled: true, Reason: "Libur mingguan (" + models.DayName(int64(local.Weekday())) + "): nyala seharian"}
	}

	minute := local.Hour()*60 + local.Minute()
	var today []models.Schedule
	for _, w := range in.Windows {
		if w.Enabled && w.DayOfWeek == int64(local.Weekday()) {
			today = append(today, w)
		}
	}
	if len(today) == 0 {
		return Decision{Enabled: true, Reason: "Tidak ada jadwal hari ini: nyala (default)"}
	}

	for _, w := range today {
		if inWindow(minute, clock(w.StartsAt), clock(w.EndsAt)) {
			return Decision{Enabled: true, Reason: fmt.Sprintf("Dalam jadwal nyala %s–%s", w.StartsAt, w.EndsAt)}
		}
	}
	return Decision{Enabled: false, Reason: "Di luar jadwal nyala hari ini"}
}

func inWindow(minute, start, end int) bool {
	if start <= end {
		return minute >= start && minute < end
	}
	return minute >= start || minute < end
}

func clock(hhmm string) int {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0
	}
	return t.Hour()*60 + t.Minute()
}

// LoadScheduleInputs reads the schedule tables for one SSID slot.
func LoadScheduleInputs(ctx context.Context, slot int) (ScheduleInputs, error) {
	in := ScheduleInputs{WeeklyDays: map[time.Weekday]bool{}, Dates: map[string]string{}}

	windows, err := model.Query[models.Schedule]().WhereEq("ssid_slot", slot).OrderBy("day_of_week").OrderBy("starts_at").Get(ctx)
	if err != nil {
		return in, err
	}
	in.Windows = windows

	holidays, err := model.Query[models.HolidaySetting]().Get(ctx)
	if err != nil {
		return in, err
	}
	for _, h := range holidays {
		switch {
		case h.DayOfWeek != nil:
			in.WeeklyDays[time.Weekday(*h.DayOfWeek)] = true
		case h.Date != nil:
			label := "tanggal merah"
			if h.Label != nil && *h.Label != "" {
				label = *h.Label
			}
			in.Dates[h.Date.Format(time.DateOnly)] = label
		}
	}

	overrides, err := model.Query[models.Override]().
		WhereEq("ssid_slot", slot).
		WhereNull("cancelled_at").
		WhereGt("ends_at", date.Now(ctx)).
		OrderByDesc("created_at").
		Get(ctx)
	if err != nil {
		return in, err
	}
	in.Overrides = overrides

	return in, nil
}

// CurrentDecision decides the kids SSID state for now.
func CurrentDecision(ctx context.Context) (Decision, error) {
	cfg := services.From(ctx).WifiMon
	in, err := LoadScheduleInputs(ctx, cfg.KidsSlot)
	if err != nil {
		return Decision{}, err
	}
	return Decide(date.Now(ctx), cfg.Location, in), nil
}

// Reconcile compares the decision with the SSID state seen at the last poll and queues an action
// when they differ. In dry-run the modem never changes, so a repeat is queued at most every 30 minutes...
func Reconcile(ctx context.Context) error {
	cfg := services.From(ctx).WifiMon

	decision, err := CurrentDecision(ctx)
	if err != nil {
		return err
	}
	if err := PutSetting(ctx, "schedule.decision", decision); err != nil {
		return err
	}

	ssid, ok, err := SeenSSID(ctx, cfg.KidsSlot)
	if err != nil || !ok || ssid.Enabled == decision.Enabled {
		return err
	}

	kind := models.ActionSSIDOff
	if decision.Enabled {
		kind = models.ActionSSIDOn
	}
	target := strconv.Itoa(cfg.KidsSlot)

	statuses := []string{models.StatusPending, models.StatusDone}
	if !services.From(ctx).Router.Writes() {
		statuses = append(statuses, models.StatusDryRun)
	}
	recent, err := db.Table("control_actions").
		WhereEq("kind", kind).
		WhereEq("target", target).
		WhereIn("status", statuses).
		WhereGt("created_at", date.Now(ctx).Add(-30*time.Minute)).
		Count(ctx)
	if err != nil || recent > 0 {
		return err
	}

	return QueueAction(ctx, kind, target, "scheduler", decision.Reason, nil)
}

// SeenSSID returns the SSID state recorded by the last device poll.
func SeenSSID(ctx context.Context, slot int) (router.SSID, bool, error) {
	var ssids []router.SSID
	if err := Setting(ctx, "router.ssids", &ssids); err != nil {
		return router.SSID{}, false, err
	}
	for _, s := range ssids {
		if s.Slot == slot {
			return s, true, nil
		}
	}
	return router.SSID{}, false, nil
}
