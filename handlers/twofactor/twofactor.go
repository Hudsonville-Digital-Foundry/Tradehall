// Package twofactor is the signed-in user's own two-factor settings page.
package twofactor

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/branding"
	"tradehall/core/models"
	"tradehall/core/twofactor"
)

const (
	// recoveryCodesKey flashes new recovery codes to the one page view that shows them.
	recoveryCodesKey = "two_factor.recovery_codes"
	// deliveryKey flashes where a setup code went.
	deliveryKey = "two_factor.setup_delivery"
)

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

// textSetup is a setup waiting for the code texted to Phone.
type textSetup struct {
	Phone    string             `json:"phone"`
	Delivery twofactor.Delivery `json:"delivery"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	required, err := twofactor.Required(r, user)
	if err != nil {
		return web.Fail(err)
	}

	canText, err := twofactor.CanText(r, user)
	if err != nil {
		return web.Fail(err)
	}

	var pending *setup
	var waiting *textSetup
	if !user.HasTwoFactor() && user.TwoFactorByText() && user.TwoFactorPhone != nil {
		delivery, _ := r.Session().Value[twofactor.Delivery](deliveryKey)
		waiting = &textSetup{Phone: models.FormatPhone(*user.TwoFactorPhone), Delivery: delivery}
	}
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
		"text_setup":     waiting,
		"can_text":       canText,
		"by_text":        user.HasTwoFactor() && user.TwoFactorByText(),
		"phone":          phoneFor(r, user),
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

// FlashDelivery shows where a setup code went on the next view of the page.
func FlashDelivery(r *web.Request, delivery twofactor.Delivery) {
	r.Session().Flash(deliveryKey, delivery)
}

// phoneFor is the number codes go to, or for setup the phone on the user's contact record.
func phoneFor(r *web.Request, user *models.User) string {
	if user.TwoFactorPhone != nil {
		return models.FormatPhone(*user.TwoFactorPhone)
	}
	if user.IsStaff() {
		return ""
	}
	contact, err := model.Query[models.ClientContact]().WhereEq("user_id", user.ID).WhereNotNull("phone").First(r)
	if err != nil || contact.Phone == nil {
		return ""
	}
	if number, ok := models.PhoneNumber(*contact.Phone); ok {
		return models.FormatPhone(number)
	}

	return *contact.Phone
}

// FlashRecoveryCodes shows new codes on the next view of the page, and never again.
func FlashRecoveryCodes(r *web.Request, codes []string) {
	r.Session().Flash(recoveryCodesKey, codes)
}
