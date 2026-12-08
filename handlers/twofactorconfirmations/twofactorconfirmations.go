package twofactorconfirmations

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/twofactor"
	settings "tradehall/handlers/twofactor"
)

type Code struct {
	Code string `json:"code"`
}

func (f *Code) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(32)))
}

// Store turns two-factor on once the user enters a code their app shows.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Code]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	codes, ok, err := twofactor.Confirm(r, user, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if !ok && user.TwoFactorByText() {
		return web.Invalid("code", "That code didn't match, or it expired. Check the newest one we sent, or send a new code.")
	}
	if !ok {
		return web.Invalid("code", "That code didn't match. Check the time on your phone and try the newest code.")
	}

	settings.FlashRecoveryCodes(r, codes)
	inertia.Flash(r, "toast", "Two-factor is on.")

	return web.Redirect(twofactor.SetupPath)
}
