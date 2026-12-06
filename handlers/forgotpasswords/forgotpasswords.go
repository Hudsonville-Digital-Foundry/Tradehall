package forgotpasswords

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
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

	user, err := model.Query[models.User]().WhereEq("email", form.Email).First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}

	if err == nil && user.IsActive() && !user.IsServiceAccount() {
		if err := auth.SendResetLink[models.User](r, form.Email); err != nil {
			return web.Fail(err)
		}
	}

	inertia.Flash(r, "toast", "If that email has an account, we've sent it a reset link.")

	return web.RedirectRoute("password.request")
}
