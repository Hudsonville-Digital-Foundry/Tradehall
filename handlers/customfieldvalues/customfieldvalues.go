package customfieldvalues

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/models"
)

type Values struct {
	CustomFields map[string]any `json:"custom_fields"`
}

// Update saves the custom fields panel of any record type's page.
func Update(r *web.Request) *web.Response {
	entity, ok := fields.From(r).Entity(r.PathValue("entity"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	user := models.CurrentUser(r)
	if !user.IsStaff() {
		return web.Abort(http.StatusForbidden)
	}
	if err := access.Authorize(r, user, entity.EditPermission); err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("record")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if _, err := entity.Find(r, id); db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	} else if err != nil {
		return web.Fail(err)
	}

	form, err := r.Bind[Values]()
	if err != nil {
		return web.Fail(err)
	}
	values, invalid, err := fields.Validate(r, entity.Key, form.CustomFields, true)
	if err != nil {
		return web.Fail(err)
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	if err := fields.Save(r, entity.Key, id, values); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Saved.")
}
