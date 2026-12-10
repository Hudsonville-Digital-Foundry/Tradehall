// Package emailtracking turns SendGrid's open and click tracking on or off, on Settings > Email.
package emailtracking

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/models"
)

// Form is which kinds of tracking are on.
type Form struct {
	Opens  bool `json:"opens"`
	Clicks bool `json:"clicks"`
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Email); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	warning, err := mailers.SaveTracking(r, mailers.TrackingSettings{Opens: form.Opens, Clicks: form.Clicks})
	if err != nil {
		return web.Fail(err)
	}
	message := "Open and click tracking saved."
	if warning != "" {
		message += " " + warning
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/settings/email")
}
