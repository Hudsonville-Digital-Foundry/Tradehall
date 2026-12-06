package clients

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/activity"
	"tradehall/core/fields"
	"tradehall/core/models"
)

type NewClient struct {
	Name         string         `json:"name"`
	Email        *string        `json:"email"`
	Phone        *string        `json:"phone"`
	Notes        *string        `json:"notes"`
	CustomFields map[string]any `json:"custom_fields"`
}

func (f *NewClient) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(50)),
	)
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.view"); err != nil {
		return web.Fail(err)
	}

	list := fields.ListFrom(r.URL.Query())
	query, err := fields.Apply(r, model.Query[models.Client](), "client", list)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := query.OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ids := []int64{}
	for _, client := range clients {
		ids = append(ids, client.ID)
	}
	customFields, err := fields.ListPageFor(r, "client", list, ids)
	if err != nil {
		return web.Fail(err)
	}
	canCreate, err := user.Can(r, "clients.manage")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Clients/Index", inertia.Props{
		"clients":       clients,
		"custom_fields": customFields,
		"can_create":    canCreate,
	})
}

func Create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), "clients.manage"); err != nil {
		return web.Fail(err)
	}

	schema, err := fields.Schema(r, "client")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Clients/Create", inertia.Props{"custom_fields": schema})
}

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), "clients.manage"); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewClient]()
	if err != nil {
		return web.Fail(err)
	}

	values, invalid, err := fields.Validate(r, "client", form.CustomFields, true)
	if err != nil {
		return web.Fail(err)
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}

	client := models.Client{Name: form.Name, Email: form.Email, Phone: form.Phone, Notes: form.Notes}
	if err := core.CreateClient(r, &client, values); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("clients.show", "client", client.ID)
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.view"); err != nil {
		return web.Fail(err)
	}

	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}

	contacts, err := model.Query[models.User]().WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	activities, err := activity.Recent(r, client.ID, 25)
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PanelFor(r, user, "client", client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Clients/Show", inertia.Props{
		"client":        client,
		"contacts":      contacts,
		"activities":    activities,
		"custom_fields": customFields,
	})
}
