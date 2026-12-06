package profile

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

type ProfileForm struct {
	Name  string `json:"name"`
	Email string `json:"email" transform:"lowercase"`
	// CurrentPassword is only needed when the email changes, since the email is how the account logs in.
	CurrentPassword *string `json:"current_password"`
}

func (f *ProfileForm) Rules(r *web.Request) (validation.Rules, error) {
	user := models.CurrentUser(r)

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]().Ignore(user.ID)),
	), nil
}

type profile struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	return inertia.Render("Settings/Profile", inertia.Props{"profile": profile{Name: user.Name, Email: user.Email}})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if form.Email != user.Email && (form.CurrentPassword == nil || !auth.CheckPassword(r, *form.CurrentPassword)) {
		return web.Invalid("current_password", "Enter your current password to change your email.")
	}

	if err := model.Update(r, user, db.Values{"name": form.Name, "email": form.Email}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Profile saved.")

	return web.Redirect("/settings/profile")
}
