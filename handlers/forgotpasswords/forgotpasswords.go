package forgotpasswords

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
)

type ForgotPassword struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("Auth/ForgotPassword")
}

// Store sends a reset link. Deactivated and service accounts get none, and the response is the
// same either way so it never reveals which addresses have accounts.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPassword]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := rate.Attempt(r, "password-reset:"+r.IP(), rate.PerMinute(5), rate.PerHour(20)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many reset requests. Please try again later."))
		}
		return web.Fail(err)
	}
	// Past a few links an hour, one address gets no more, so nobody can flood someone's inbox. The
	// answer stays the same, so it still says nothing about which addresses have accounts.
	if _, err := rate.Attempt(r, "password-reset-email:"+form.Email, rate.PerHour(3)); err != nil {
		if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return sent(r)
		}
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().WhereEq("email", form.Email).First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}

	if err == nil && user.IsActive() && !user.IsServiceAccount() {
		if err := auth.SendResetLink[models.User](r, form.Email); err != nil {
			return web.Fail(err)
		}
	}

	return sent(r)
}

func sent(r *web.Request) *web.Response {
	inertia.Flash(r, "toast", "If that email has an account, we've sent it a reset link.")

	return web.RedirectRoute("password.request")
}
