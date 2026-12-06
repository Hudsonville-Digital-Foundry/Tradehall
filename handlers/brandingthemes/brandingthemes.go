package brandingthemes

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/models"
)

type ThemeForm struct {
	Preset      string            `json:"preset"`
	Light       map[string]string `json:"light"`
	Dark        map[string]string `json:"dark"`
	Radius      float64           `json:"radius"`
	FontSans    string            `json:"font_sans"`
	FontHeading string            `json:"font_heading"`
	Appearance  string            `json:"appearance"`
}

func (f *ThemeForm) Rules() validation.Rules {
	fonts := make([]string, len(branding.Fonts))
	for i, font := range branding.Fonts {
		fonts[i] = font.Key
	}

	return validation.For(f,
		rule.Field(&f.Preset, rule.Max(40)),
		rule.Field(&f.Light, rule.Required, rule.Func(colors)),
		rule.Field(&f.Dark, rule.Required, rule.Func(colors)),
		rule.Field(&f.Radius, rule.Between(0, 2)),
		rule.Field(&f.FontSans, rule.Required, rule.In(fonts...)),
		rule.Field(&f.FontHeading, rule.Required, rule.In(fonts...)),
		rule.Field(&f.Appearance, rule.Required, rule.In(branding.Appearances...)),
	)
}

// colors accepts only known tokens holding a colour, since the theme is written into every page's CSS.
func colors(_ context.Context, field validation.Field) error {
	values, _ := field.Value.(map[string]string)
	for token, value := range values {
		if !branding.IsToken(token) {
			return field.Fail("The :attribute has an unknown colour, " + token + ".")
		}
		if !branding.IsColor(value) {
			return field.Fail("The " + token + " colour must be a hex, rgb, hsl, or oklch colour.")
		}
	}

	return nil
}

func Edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	theme, err := branding.CurrentTheme(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Theme", inertia.Props{
		"theme":       theme,
		"presets":     branding.Presets(),
		"tokens":      branding.Tokens,
		"fonts":       branding.Fonts,
		"appearances": branding.Appearances,
	})
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ThemeForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = branding.SaveTheme(r, branding.Theme{
		Preset:      form.Preset,
		Light:       form.Light,
		Dark:        form.Dark,
		Radius:      form.Radius,
		FontSans:    form.FontSans,
		FontHeading: form.FontHeading,
		Appearance:  form.Appearance,
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Theme saved.")

	// The theme is in the root view, which only a full page load renders again...
	return inertia.Location("/settings/branding/theme")
}

// Destroy goes back to the default theme.
func Destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	if err := branding.ResetTheme(r); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Theme reset to the default.")

	return inertia.Location("/settings/branding/theme")
}
