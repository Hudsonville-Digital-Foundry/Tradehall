// Package autoupdates saves whether, and when, Tradehall installs new releases by itself.
package autoupdates

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/updates"
)

type AutoUpdateForm struct {
	Mode string `json:"mode"`
	Hour int    `json:"hour"`
}

func (f *AutoUpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Mode, rule.Required, rule.In(updates.AutoModes...)),
		rule.Field(&f.Hour, rule.Min(0), rule.Max(23)),
	)
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Updates); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[AutoUpdateForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Mode != "off" && updates.Method(r) == "" {
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: updates.ErrNoUpdater.Error()})
	}

	if err := updates.SaveAutoUpdate(r, updates.AutoUpdate{Mode: form.Mode, Hour: form.Hour}); err != nil {
		return web.Fail(err)
	}

	message := "Automatic updates are off."
	if form.Mode != "off" {
		message = "Automatic updates saved."
	}
	inertia.Flash(r, "toast", message)

	return web.RedirectRoute("settings.updates")
}
