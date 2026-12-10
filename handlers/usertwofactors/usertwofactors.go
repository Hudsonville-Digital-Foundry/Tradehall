package usertwofactors

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/twofactor"
	"tradehall/handlers/users"
)

// Destroy turns off another user's two-factor, for someone who lost their phone and their
// recovery codes. If their role requires it, they set it up again at their next sign-in.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := users.Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if account.ID == user.ID {
		inertia.Flash(r, "toast", "Turn off your own two-factor under Settings, Two-factor.")

		return web.Back()
	}

	if err := twofactor.Disable(r, &account); err != nil {
		return web.Fail(err)
	}
	if err := users.Audit(r, "user.two_factor_reset", "Turned off two-factor for "+account.Name, account, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Two-factor is off for "+account.Name+". They can sign in with their password alone.")

	return web.Back()
}
