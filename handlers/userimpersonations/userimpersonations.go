// Package userimpersonations starts a staff member's view of the portal as a client contact.
package userimpersonations

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/impersonation"
	"tradehall/core/models"
)

type Start struct {
	Reason   string `json:"reason"`
	Password string `json:"password"`
}

func (f *Start) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
		rule.Field(&f.Password, rule.Required),
	)
}

// Store signs the staff member in as the contact, read-only, once they give a reason and confirm
// their own password.
func Store(r *web.Request) *web.Response {
	staff := models.CurrentUser(r)
	canView, err := staff.Can(r, access.Impersonate)
	if err != nil {
		return web.Fail(err)
	}
	canAct, err := staff.Can(r, access.ImpersonateWrite)
	if err != nil {
		return web.Fail(err)
	}
	if !staff.IsStaff() || !(canView || canAct) {
		return web.Abort(http.StatusForbidden)
	}

	contact, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	if contact.ClientID == nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := access.AuthorizeClient(r, staff, *contact.ClientID, "clients.view"); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[Start]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "impersonate:" + strconv.FormatInt(staff.ID, 10)
	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("password", "Too many tries. Please wait a minute."))
		}

		return web.Fail(err)
	}
	if !auth.CheckPassword(r, form.Password) {
		if err := rate.Hit(r, key, limit); err != nil {
			return web.Fail(err)
		}

		return web.Invalid("password", "That isn't your password.")
	}

	if err := impersonation.Start(r, staff, &contact, strings.TrimSpace(form.Reason), canAct); err != nil {
		if errors.Is(err, impersonation.ErrNotAContact) {
			return web.Invalid("reason", "Only a client contact who can sign in can be viewed as.")
		}

		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	inertia.Flash(r, "toast", "Viewing the portal as "+contact.Name+".")

	return web.Redirect("/portal")
}
