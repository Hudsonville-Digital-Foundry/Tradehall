// Package setup claims a fresh install: the first account becomes the owner.
package setup

import (
	"context"
	"log/slog"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

const tokenKey = "setup:token"

type Owner struct {
	Token    string `json:"token"`
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Owner) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
	)
}

// Needed reports whether this is a fresh install with no accounts. Once the first one exists,
// setup is closed for good.
func Needed(ctx context.Context) (bool, error) {
	exists, err := model.Query[models.User]().Exists(ctx)

	return !exists, err
}

// Create shows the setup form. The token goes to the server log, so only someone who can read the
// logs can claim the owner account of a fresh install on a public address.
func Create(r *web.Request) *web.Response {
	needed, err := Needed(r)
	if err != nil {
		return web.Fail(err)
	}
	if !needed {
		return web.RedirectRoute("login")
	}

	token, err := cache.Remember(r, tokenKey, 24*time.Hour, func(context.Context) (string, error) {
		return str.Random(32), nil
	})
	if err != nil {
		return web.Fail(err)
	}
	slog.WarnContext(r, "Tradehall has no accounts yet. Finish setup at /setup with token "+token)

	return inertia.Render("Auth/Setup")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Owner]()
	if err != nil {
		return web.Fail(err)
	}

	needed, err := Needed(r)
	if err != nil {
		return web.Fail(err)
	}
	if !needed {
		return web.RedirectRoute("login")
	}

	expected, found, err := cache.Get[string](r, tokenKey)
	if err != nil {
		return web.Fail(err)
	}
	if !found || expected != form.Token {
		return web.Invalid("token", "That isn't the setup token from the server log.")
	}

	// No transaction: FirstOrCreate lets a half-finished attempt be retried...
	role, _, err := model.FirstOrCreate[models.Role](r, db.Values{"name": "Owner"}, nil)
	if err != nil {
		return web.Fail(err)
	}
	_, _, err = model.FirstOrCreate[models.RolePermission](r,
		db.Values{"role_id": role.ID, "permission": access.Everything}, nil)
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	owner := models.User{Name: form.Name, Email: form.Email, Password: hashed, RoleID: &role.ID}
	if err := model.Create(r, &owner); err != nil {
		return web.Fail(err)
	}

	if err := cache.Forget(r, tokenKey); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &owner, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("home")
}
