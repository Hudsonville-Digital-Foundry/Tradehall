package recoverycodes

import (
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/twofactor"
	settings "tradehall/handlers/twofactor"
)

// Store replaces the user's recovery codes, after they confirm their password.
func Store(r *web.Request) *web.Response {
	if _, err := r.Validate[settings.PasswordCheck](); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if !user.HasTwoFactor() {
		return web.Redirect(twofactor.SetupPath)
	}

	codes, err := twofactor.RegenerateRecoveryCodes(r, user)
	if err != nil {
		return web.Fail(err)
	}
	settings.FlashRecoveryCodes(r, codes)

	return web.Redirect(twofactor.SetupPath)
}
