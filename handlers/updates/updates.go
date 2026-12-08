package updates

import (
	"html/template"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/updates"
)

func Show(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Updates); err != nil {
		return web.Fail(err)
	}

	config := updates.Settings(r)
	status, err := updates.CurrentStatus(r)
	if err != nil {
		return web.Fail(err)
	}

	progress, err := updates.CurrentProgress(r)
	if err != nil {
		return web.Fail(err)
	}
	hookRun, err := updates.LastHookRun(r)
	if err != nil {
		return web.Fail(err)
	}
	auto, err := updates.CurrentAutoUpdate(r)
	if err != nil {
		return web.Fail(err)
	}

	notes := template.HTML("")
	if status.Latest != nil {
		notes = markdown.HTML(status.Latest.Notes)
	}

	return inertia.Render("Settings/Updates", inertia.Props{
		"running":          updates.Current(),
		"install":          updates.Install(r),
		"image":            "ghcr.io/" + config.Repository,
		"checks_enabled":   config.Check,
		"channel":          config.Channel,
		"status":           status,
		"notes_html":       notes,
		"available":        status.Latest != nil && status.Latest.IsNewer(),
		"min_upgrade_from": updates.MinUpgradeFrom,
		"modules":          core.RegistryFrom(r).Manifests(),
		"method":           updates.Method(r),
		"updater":          updates.Updater(r),
		"progress":         progress,
		"hook_run":         hookRun,
		"auto":             auto,
	})
}
