// Package updateprogress tells the settings page how a running update is going. The page polls
// it with fetch, because Tradehall itself restarts partway through.
package updateprogress

import (
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/updates"
)

func Show(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Updates); err != nil {
		return web.Fail(err)
	}

	progress, err := updates.CurrentProgress(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"running": updates.Current(), "progress": progress})
}
