// Package emailevents saves the key that verifies SendGrid's event webhook, from Settings > Email.
package emailevents

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/models"
)

type Form struct {
	PublicKey string `json:"public_key"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.PublicKey, rule.Max(2000)))
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Email); err != nil {
		return web.Fail(err)
	}
	current, err := mailers.CurrentEvents(r)
	if err != nil {
		return web.Fail(err)
	}
	if current.FromEnv {
		return web.Invalid("public_key", "The environment sets SENDGRID_WEBHOOK_PUBLIC_KEY, so it can't be changed here.")
	}

	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	key := strings.TrimSpace(form.PublicKey)
	if key != "" {
		if _, err := mailers.ParsePublicKey(key); err != nil {
			return web.Invalid("public_key", "That isn't SendGrid's verification key: "+err.Error()+".")
		}
	}
	if err := mailers.SaveEvents(r, key); err != nil {
		return web.Fail(err)
	}

	if key == "" {
		inertia.Flash(r, "toast", "Delivery events are off.")
	} else {
		inertia.Flash(r, "toast", "Delivery events are on. Bounces and unsubscribes now show on contacts.")
	}

	return web.Redirect("/settings/email")
}
