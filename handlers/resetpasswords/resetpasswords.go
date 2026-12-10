package resetpasswords

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
)

type ResetPassword struct {
	Token    string `json:"token"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *ResetPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
	)
}

type ResetLink struct {
	Email string `json:"email"`
}

func Create(r *web.Request) *web.Response {
	link, err := r.Query[ResetLink]()
	if err != nil {
		return web.Fail(err)
	}

	token := r.PathValue("token")
	user, err := auth.ValidateResetToken[models.User](r, link.Email, token)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Auth/ResetPassword", inertia.Props{"token": token, "email": link.Email, "valid": user != nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ResetPassword]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := rate.Attempt(r, "password-reset-token:"+r.IP(), rate.PerMinute(5), rate.PerHour(30)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many attempts. Please try again later."))
		}
		return web.Fail(err)
	}

	user, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	if user.IsActive() {
		if err := auth.Login(r, user, false); err != nil {
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("home")
}
