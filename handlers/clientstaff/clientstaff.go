package clientstaff

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
)

type StaffForm struct {
	UserIDs []int64 `json:"user_ids"`
}

// Update sets who on staff is assigned to the client.
func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if err := access.AuthorizeClientRecord(r, user, client, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StaffForm]()
	if err != nil {
		return web.Fail(err)
	}

	problem, err := core.SetClientStaff(r, user, client, form.UserIDs)
	if err != nil {
		return web.Fail(err)
	}
	if problem != "" {
		return web.Invalid("user_ids", problem)
	}
	inertia.Flash(r, "toast", "Saved who's assigned to "+client.Name+".")

	return web.Back()
}
