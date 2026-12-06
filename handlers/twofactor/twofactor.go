// Package twofactor is the signed-in user's own two-factor settings page.
package twofactor

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/branding"
	"tradehall/core/models"
	"tradehall/core/twofactor"
)

// recoveryCodesKey flashes new recovery codes to the one page view that shows them.
const recoveryCodesKey = "two_factor.recovery_codes"

type PasswordCheck struct {
	CurrentPassword string `json:"current_password"`
}

func (f *PasswordCheck) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword))
}

type setup struct {
	QRCode string `json:"qr_code"`
	Secret string `json:"secret"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	required, err := twofactor.Required(r, user)
	if err != nil {
		return web.Fail(err)
	}

	var pending *setup
	if !user.HasTwoFactor() && user.TwoFactorSecret != nil {
		brand, err := branding.Current(r)
		if err != nil {
			return web.Fail(err)
		}
		secret := user.TwoFactorSecret.Value
		svg, err := twofactor.QRCode(twofactor.URI(brand.Name, user.Email, secret))
		if err != nil {
			return web.Fail(err)
		}
		pending = &setup{QRCode: svg, Secret: secret}
	}

	codes, _ := r.Session().Value[[]string](recoveryCodesKey)

	return inertia.Render("Settings/TwoFactor", inertia.Props{
		"enabled":        user.HasTwoFactor(),
		"required":       required,
		"setup":          pending,
		"recovery_codes": codes,
		"remaining":      twofactor.RemainingRecoveryCodes(user),
	})
}

// Store starts setup with a new key for the user's authenticator app.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.HasTwoFactor() {
		return web.Redirect(twofactor.SetupPath)
	}

	if _, err := twofactor.Begin(r, user); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(twofactor.SetupPath)
}

// Destroy turns two-factor off, unless the user's role requires it.
func Destroy(r *web.Request) *web.Response {
	if _, err := r.Validate[PasswordCheck](); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	required, err := twofactor.Required(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if required && user.HasTwoFactor() {
		return web.Invalid("current_password", "Your role requires two-factor, so it can't be turned off.")
	}

	if err := twofactor.Disable(r, user); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Two-factor is off.")

	return web.Redirect(twofactor.SetupPath)
}

// FlashRecoveryCodes shows new codes on the next view of the page, and never again.
func FlashRecoveryCodes(r *web.Request, codes []string) {
	r.Session().Flash(recoveryCodesKey, codes)
}
