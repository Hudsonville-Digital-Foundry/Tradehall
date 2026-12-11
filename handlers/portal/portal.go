package portal

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/activity"
	"tradehall/core/branding"
	"tradehall/core/fields"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.ClientID == nil {
		return web.Abort(http.StatusNotFound)
	}

	client, err := model.Find[models.Client](r, *user.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	hidden, err := core.RegistryFrom(r).HiddenPortalActivity(r, user)
	if err != nil {
		return web.Fail(err)
	}
	activities, err := activity.RecentForClientView(r, client.ID, hidden, 10)
	if err != nil {
		return web.Fail(err)
	}

	customFields, err := fields.PortalPanelFor(r, "client", client.ID)
	if err != nil {
		return web.Fail(err)
	}
	brand, err := branding.CurrentProfile(r)
	if err != nil {
		return web.Fail(err)
	}
	tasks, err := core.RegistryFrom(r).PortalTasksFor(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Portal/Home", inertia.Props{
		"client":        client,
		"welcome_html":  markdown.NoteOf(brand.PortalWelcome),
		"activities":    activities,
		"custom_fields": customFields,
		"tasks":         tasks,
	})
}
