// Package impersonations is the log of staff viewing the portal as client contacts, and the
// session in progress, which staff switch to acting as the contact or end.
package impersonations

import (
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/impersonation"
	"tradehall/core/models"
)

// Index lists the latest sessions, newest first, with what each changed.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Users); err != nil {
		return web.Fail(err)
	}
	if !user.IsStaff() {
		return web.Abort(http.StatusForbidden)
	}

	rows, err := impersonation.Latest(r, 100, 0)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Impersonations", inertia.Props{"impersonations": rows})
}

type Switch struct {
	Reason string `json:"reason"`
}

func (f *Switch) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Reason, rule.Required, rule.Max(500)))
}

// Update switches the session in progress from viewing to acting as the contact.
func Update(r *web.Request) *web.Response {
	current, ok := impersonation.Current(r)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if !current.CanAct {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[Switch]()
	if err != nil {
		return web.Fail(err)
	}
	if current.Mode != impersonation.ActAs {
		if err := impersonation.Act(r, current, strings.TrimSpace(form.Reason)); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", "Acting as "+current.ContactName+". What you change is logged.")

	return web.Back()
}

// Destroy ends the session in progress and returns staff to the contact's client.
func Destroy(r *web.Request) *web.Response {
	current, ok := impersonation.Current(r)
	if !ok {
		return web.Redirect("/")
	}
	if err := impersonation.End(r, current, impersonation.Returned); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	inertia.Flash(r, "toast", "Back to your own account.")

	return web.Redirect(impersonation.BackTo(current))
}
