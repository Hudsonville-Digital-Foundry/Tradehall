package branding

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	corebranding "tradehall/core/branding"
	"tradehall/core/models"
)

type BrandingForm struct {
	Name          *string `json:"name"`
	Color         *string `json:"color"`
	SupportEmail  *string `json:"support_email"`
	SupportPhone  *string `json:"support_phone"`
	PortalWelcome *string `json:"portal_welcome"`
	HidePoweredBy bool    `json:"hide_powered_by"`
}

func (f *BrandingForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(100)),
		rule.Field(&f.Color, rule.HexColor),
		rule.Field(&f.SupportEmail, rule.Email, rule.Max(255)),
		rule.Field(&f.SupportPhone, rule.Max(50)),
		rule.Field(&f.PortalWelcome, rule.Max(1000)),
	)
}

func Edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	profile, err := corebranding.CurrentProfile(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Branding", inertia.Props{
		"profile":       profile,
		"default_name":  config.From(r).App.Name,
		"default_color": corebranding.DefaultColor,
	})
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[BrandingForm]()
	if err != nil {
		return web.Fail(err)
	}

	profile, err := corebranding.CurrentProfile(r)
	if err != nil {
		return web.Fail(err)
	}
	profile.Name = ""
	if form.Name != nil {
		profile.Name = strings.TrimSpace(*form.Name)
	}
	profile.Color = nil
	if form.Color != nil {
		color := strings.ToLower(*form.Color)
		profile.Color = &color
	}
	profile.SupportEmail = form.SupportEmail
	profile.SupportPhone = form.SupportPhone
	profile.PortalWelcome = form.PortalWelcome
	profile.HidePoweredBy = form.HidePoweredBy

	if err := corebranding.Save(r, profile); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Branding saved.")

	return web.Redirect("/settings/branding")
}
