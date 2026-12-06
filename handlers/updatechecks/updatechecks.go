// Package updatechecks checks for a new release now instead of waiting for the daily check.
package updatechecks

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/updates"
)

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Updates); err != nil {
		return web.Fail(err)
	}

	if !updates.Settings(r).Check {
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: "Update checks are turned off."})
	}

	status, err := updates.Check(r)
	if err != nil {
		return web.Fail(err)
	}

	message := "You're on the latest version."
	switch {
	case status.Error != nil:
		message = "Couldn't reach GitHub. The reason is below."
	case status.Latest != nil && status.Latest.IsNewer():
		message = "Tradehall " + status.Latest.Version + " is available."
	}
	inertia.Flash(r, "toast", message)

	return web.RedirectRoute("settings.updates")
}
