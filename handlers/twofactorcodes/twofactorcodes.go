// Package twofactorcodes sends a new sign-in code to someone waiting at the second step.
package twofactorcodes

import (
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/twofactor"
)

func Store(r *web.Request) *web.Response {
	challenge, ok := twofactor.PendingChallenge(r)
	if !ok {
		inertia.Flash(r, "toast", "That sign-in timed out. Enter your password again.")

		return web.RedirectRoute("login")
	}
	user, err := model.Find[models.User](r, challenge.UserID)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err != nil || !user.IsActive() || !user.TwoFactorByText() {
		return web.RedirectRoute("login")
	}

	delivery, err := twofactor.SendCode(r, &user)
	if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return web.Fail(tooMany.On("code", "Codes went out recently. You can send another "+twofactor.Wait(tooMany)+"."))
	}
	if err != nil {
		return web.Fail(err)
	}
	twofactor.RememberDelivery(r, delivery)
	inertia.Flash(r, "toast", "Sent a new code to "+delivery.To+".")

	return web.Back()
}
