// Package activity shows the activity log ("Log aktivitas").
package activity

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type Page struct {
	Actions []models.ControlAction
	Logs    []models.ActivityLog
}

func Index(r *web.Request) *web.Response {
	var page Page
	var err error

	if page.Actions, err = model.Query[models.ControlAction]().OrderByDesc("id").Limit(50).Get(r); err != nil {
		return web.Fail(err)
	}
	if page.Logs, err = model.Query[models.ActivityLog]().OrderByDesc("id").Limit(200).Get(r); err != nil {
		return web.Fail(err)
	}

	return web.View("activity.index", page)
}
