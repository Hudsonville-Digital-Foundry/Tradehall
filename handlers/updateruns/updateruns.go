// Package updateruns installs the newest release now, through the host's updater or the hosting
// platform's deploy hook.
package updateruns

import (
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/updates"
)

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Updates); err != nil {
		return web.Fail(err)
	}

	release, err := updates.Available(r)
	if err != nil {
		return web.Fail(err)
	}
	if release == nil {
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: "There's no newer release to install."})
	}

	switch updates.Method(r) {
	case updates.MethodUpdater:
		_, err = updates.RequestUpdate(r, release.Version, user.Name, false)
		if errors.Is(err, updates.ErrUpdateRunning) {
			return web.Fail(&web.Error{Status: http.StatusConflict, Message: err.Error()})
		}
		if err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "toast", "Updating to Tradehall "+release.Version+". Tradehall restarts in a minute or two.")
	case updates.MethodHook:
		if _, err := updates.TriggerHook(r, release.Version, user.Name); err != nil {
			inertia.Flash(r, "toast", err.Error())
			return web.RedirectRoute("settings.updates")
		}
		inertia.Flash(r, "toast", "Asked your hosting platform to deploy Tradehall "+release.Version+".")
	default:
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: updates.ErrNoUpdater.Error()})
	}

	return web.RedirectRoute("settings.updates")
}
