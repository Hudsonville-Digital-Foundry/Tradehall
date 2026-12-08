// Package twofactortexts starts two-factor with codes texted to the user's phone, for client
// contacts who'd rather not install an authenticator app.
package twofactortexts

import (
	"errors"

	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/twofactor"
	settings "tradehall/handlers/twofactor"
)

type Phone struct {
	Phone string `json:"phone"`
}

func (f *Phone) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Phone, rule.Required, rule.Max(32)))
}

// Store texts a code to the phone. Two-factor turns on when the user enters it.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.HasTwoFactor() {
		return web.Redirect(twofactor.SetupPath)
	}
	allowed, err := twofactor.CanText(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Invalid("phone", "Codes by text aren't available for your account. Use an authenticator app.")
	}

	form, err := r.Validate[Phone]()
	if err != nil {
		return web.Fail(err)
	}
	phone, ok := models.PhoneNumber(form.Phone)
	if !ok {
		return web.Invalid("phone", "Enter a mobile number, such as (616) 555-0100.")
	}

	delivery, err := twofactor.BeginText(r, user, phone)
	if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return web.Fail(tooMany.On("phone", "A code went out recently. You can send another "+twofactor.Wait(tooMany)+"."))
	}
	if err != nil {
		return web.Fail(err)
	}
	settings.FlashDelivery(r, delivery)

	return web.Redirect(twofactor.SetupPath)
}
