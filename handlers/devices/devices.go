// Package devices lists devices seen on the modem and edits their alias and group.
package devices

import (
	"strings"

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

type Filters struct {
	Status string `json:"status"`
	Port   string `json:"port"`
	Q      string `json:"q"`
}

type IndexPage struct {
	Devices []models.Device
	Filters Filters
	Ports   []string
	Groups  map[int64]string
	MyIP    string
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	q := model.Query[models.Device]()
	switch filters.Status {
	case "online":
		q = q.WhereEq("online", true)
	case "offline":
		q = q.WhereEq("online", false)
	}
	if filters.Port != "" {
		q = q.WhereEq("port", filters.Port)
	}
	if term := strings.TrimSpace(filters.Q); term != "" {
		like := "%" + term + "%"
		q = q.WhereGroup(func(w *model.Builder[models.Device]) *model.Builder[models.Device] {
			return w.WhereLike("alias", like, false).OrWhereLike("host_name", like, false).OrWhereLike("mac", like, false).OrWhereLike("ip", like, false)
		})
	}

	devices, err := q.OrderByDesc("online").OrderByDesc("last_seen_at").OrderBy("id").Limit(300).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	ports, err := db.Table("devices").WhereNotNull("port").Distinct().OrderBy("port").Pluck[string](r, "port")
	if err != nil {
		return web.Fail(err)
	}

	groups, err := groupNames(r)
	if err != nil {
		return web.Fail(err)
	}

	page := IndexPage{Devices: devices, Filters: filters, Ports: ports, Groups: groups, MyIP: r.IP()}
	res := web.View("devices.index", page)
	if r.Header.Get("HX-Request") != "" {
		res = res.Fragment("rows")
	}
	return res
}

type ShowPage struct {
	Device    models.Device
	Group     string
	Groups    []string
	Domains   []Domain
	Actions   []models.ControlAction
	Writes    bool
	Current   bool
	Durations []Duration
}

// Duration is one temporary-block button.
type Duration struct {
	Minutes int
	Label   string
}

var durations = []Duration{{5, "5 menit"}, {30, "30 menit"}, {60, "1 jam"}}

type Domain struct {
	Domain  string `json:"domain"`
	Queries int64  `json:"queries"`
	LastAt  string `json:"last_at"`
}

func Show(r *web.Request) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}

	page := ShowPage{
		Device:    device,
		Writes:    services.From(r).WifiMon.RouterWrite,
		Current:   device.IP != nil && *device.IP == r.IP(),
		Durations: durations,
	}
	if device.DeviceGroupID != nil {
		group, err := model.Find[models.DeviceGroup](r, *device.DeviceGroupID)
		if err != nil {
			return web.Fail(err)
		}
		page.Group = group.Name
	}

	if page.Groups, err = db.Table("device_groups").OrderBy("name").Pluck[string](r, "name"); err != nil {
		return web.Fail(err)
	}

	page.Domains, err = db.Table("dns_daily").
		Select("domain").
		SelectRaw("sum(queries) as queries, to_char(max(last_at), 'YYYY-MM-DD HH24:MI') as last_at").
		WhereEq("mac", device.MAC).
		WhereGe("day", date.Now(r).AddDate(0, 0, -7).Format("2006-01-02")).
		GroupBy("domain").
		OrderByDesc("queries").
		Limit(20).
		Get[Domain](r)
	if err != nil {
		return web.Fail(err)
	}

	if page.Actions, err = model.Query[models.ControlAction]().WhereEq("target", device.MAC).OrderByDesc("id").Limit(10).Get(r); err != nil {
		return web.Fail(err)
	}

	return web.View("devices.show", page)
}

type DeviceForm struct {
	Alias *string `json:"alias"`
	Group *string `json:"group"`
}

func (f *DeviceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Alias, rule.Max(60)),
		rule.Field(&f.Group, rule.Max(40)),
	)
}

func Update(r *web.Request) *web.Response {
	device, err := model.Find[models.Device](r, r.PathValue("device"))
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[DeviceForm]()
	if err != nil {
		return web.Fail(err)
	}

	values := db.Values{"alias": form.Alias, "device_group_id": nil}
	if form.Group != nil && strings.TrimSpace(*form.Group) != "" {
		id, err := groupID(r, strings.TrimSpace(*form.Group))
		if err != nil {
			return web.Fail(err)
		}
		values["device_group_id"] = id
	}

	oldLabel := device.Label()
	if err := model.Update(r, &device, values); err != nil {
		return web.Fail(err)
	}
	if newLabel := device.Label(); newLabel != oldLabel {
		actions.Log(r, "info", "perangkat", "Nama perangkat %s diubah: %s → %s", device.MAC, oldLabel, newLabel)
	}

	return web.RedirectRoute("devices.show", "device", device.ID).With("status", "Perangkat disimpan.")
}

func groupID(r *web.Request, name string) (int64, error) {
	now := date.Now(r)
	if _, err := db.Table("device_groups").InsertOrIgnore(r, db.Values{"name": name, "created_at": now, "updated_at": now}); err != nil {
		return 0, err
	}
	return db.Table("device_groups").WhereEq("name", name).Value[int64](r, "id")
}

func groupNames(r *web.Request) (map[int64]string, error) {
	groups, err := model.Query[models.DeviceGroup]().Get(r)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, g := range groups {
		names[g.ID] = g.Name
	}
	return names, nil
}
