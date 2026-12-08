package twofactorchallenges

import (
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/twofactor"
)

type Code struct {
	Code string `json:"code"`
}

func (f *Code) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(32)))
}

// Create asks for the second step's code. For someone who gets codes by text, the first view
// sends one.
func Create(r *web.Request) *web.Response {
	challenge, ok := twofactor.PendingChallenge(r)
	if !ok {
		return web.RedirectRoute("login")
	}
	user, err := model.Find[models.User](r, challenge.UserID)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err != nil || !user.IsActive() {
		twofactor.ForgetChallenge(r)

		return web.RedirectRoute("login")
	}

	props := inertia.Props{"by_text": user.TwoFactorByText(), "delivery": nil, "wait": nil}
	if user.TwoFactorByText() {
		delivery, sent := twofactor.ChallengeDelivery(r)
		if !sent {
			delivery, err = twofactor.SendCode(r, &user)
			if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
				props["wait"] = "We sent a code a moment ago. Use it if you have it, or send a new one " + twofactor.Wait(tooMany) + "."
				return inertia.Render("Auth/TwoFactorChallenge", props)
			} else if err != nil {
				return web.Fail(err)
			}
			twofactor.RememberDelivery(r, delivery)
		}
		props["delivery"] = delivery
	}

	return inertia.Render("Auth/TwoFactorChallenge", props)
}

// Store finishes a sign-in held at the second step, with a code from the authenticator app or a
// recovery code.
func Store(r *web.Request) *web.Response {
	challenge, ok := twofactor.PendingChallenge(r)
	if !ok {
		inertia.Flash(r, "toast", "That sign-in timed out. Enter your password again.")

		return web.RedirectRoute("login")
	}

	form, err := r.Validate[Code]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "two-factor:" + strconv.FormatInt(challenge.UserID, 10)
	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("code", "Too many codes tried. Wait a minute and try again."))
		}

		return web.Fail(err)
	}

	user, err := model.Find[models.User](r, challenge.UserID)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err != nil || !user.IsActive() {
		twofactor.ForgetChallenge(r)

		return web.RedirectRoute("login")
	}

	method, err := twofactor.Verify(r, &user, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if method == twofactor.Failed {
		if err := rate.Hit(r, key, limit); err != nil {
			return web.Fail(err)
		}

		if user.TwoFactorByText() {
			return web.Invalid("code", "That code didn't work. Check the newest one we sent, or send a new code.")
		}

		return web.Invalid("code", "That code didn't work. Check your app and try again.")
	}

	if err := rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}
	twofactor.ForgetChallenge(r)
	if err := auth.Login(r, &user, challenge.Remember); err != nil {
		return web.Fail(err)
	}

	if method == twofactor.RecoveryCode {
		left := twofactor.RemainingRecoveryCodes(&user)
		inertia.Flash(r, "toast", fmt.Sprintf("You used a recovery code. %d left. Make new ones under Settings, Two-factor.", left))
	}

	return auth.RedirectIntendedRoute("home")
}
