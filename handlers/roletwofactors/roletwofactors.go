package roletwofactors

import (
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/models"
)

type Requirement struct {
	Required bool `json:"required"`
}

// Update turns the two-factor requirement on or off for a role. It works on the owner's role too,
// which the role form leaves alone.
func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}

	role, err := model.FromRoute[models.Role](r, "role")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[Requirement]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &role, db.Values{"requires_two_factor": form.Required}); err != nil {
		return web.Fail(err)
	}

	summary := "Made two-factor optional for the " + role.Name + " role"
	if form.Required {
		summary = "Required two-factor for the " + role.Name + " role"
	}
	if err := audit.Record(r, audit.Change{Action: "role.two_factor_changed", Summary: summary, Subject: "role", SubjectID: role.ID}); err != nil {
		return web.Fail(err)
	}
	if form.Required {
		inertia.Flash(r, "toast", fmt.Sprintf("Everyone with the %s role now sets up two-factor before anything else.", role.Name))
	} else {
		inertia.Flash(r, "toast", fmt.Sprintf("Two-factor is optional for the %s role.", role.Name))
	}

	return web.Back()
}
