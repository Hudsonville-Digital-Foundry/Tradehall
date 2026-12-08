// Package branding is how the installation presents itself: its name, logo, favicon, theme, email
// look, and the owner's custom code, on staff pages, the client portal, the login page, and email.
//
// Everything a client sees should read its name and look from here rather than from APP_NAME or
// hard-coded copy.
package branding

import (
	"context"
	"encoding/base64"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/str"

	"tradehall/core/settings"
)

const (
	profileKey  = "branding.profile"
	logoKey     = "branding.logo"
	darkLogoKey = "branding.logo_dark"
	faviconKey  = "branding.favicon"
)

// DefaultColor is the accent colour when none is set: Tailwind's amber-700, the colour Tradehall
// shipped with.
const DefaultColor = "#b45309"

type Profile struct {
	// Name is the business name. Empty means the app's configured name.
	Name string `json:"name"`
	// Color is the accent colour from before the theme editor; a saved theme replaces it.
	Color         *string `json:"color"`
	SupportEmail  *string `json:"support_email"`
	SupportPhone  *string `json:"support_phone"`
	PortalWelcome *string `json:"portal_welcome"`
	HidePoweredBy bool    `json:"hide_powered_by"`
	EmailFooter   *string `json:"email_footer"`
	// LogoVersion and FaviconVersion change with each upload, so browsers fetch a replaced image
	// instead of a cached one.
	LogoVersion     *string `json:"logo_version"`
	DarkLogoVersion *string `json:"logo_dark_version"`
	FaviconVersion  *string `json:"favicon_version"`
}

// Brand is the branding pages and emails use, with defaults filled in.
type Brand struct {
	Name    string  `json:"name"`
	Color   string  `json:"color"`
	LogoURL *string `json:"logo_url"`
	// DarkLogoURL is the logo for dark backgrounds: dark mode, and a dark sidebar.
	DarkLogoURL   *string `json:"logo_dark_url"`
	FaviconURL    *string `json:"favicon_url"`
	SupportEmail  *string `json:"support_email"`
	SupportPhone  *string `json:"support_phone"`
	PortalWelcome *string `json:"portal_welcome"`
	EmailFooter   *string `json:"email_footer"`
	PoweredBy     bool    `json:"powered_by"`
}

func CurrentProfile(ctx context.Context) (Profile, error) {
	profile, _, err := settings.Get[Profile](ctx, profileKey)

	return profile, err
}

func Save(ctx context.Context, profile Profile) error {
	return settings.Put(ctx, profileKey, profile)
}

func Current(ctx context.Context) (Brand, error) {
	profile, err := CurrentProfile(ctx)
	if err != nil {
		return Brand{}, err
	}
	theme, err := CurrentTheme(ctx)
	if err != nil {
		return Brand{}, err
	}

	brand := Brand{
		Name:          strings.TrimSpace(profile.Name),
		Color:         DefaultColor,
		SupportEmail:  profile.SupportEmail,
		SupportPhone:  profile.SupportPhone,
		PortalWelcome: profile.PortalWelcome,
		EmailFooter:   profile.EmailFooter,
		PoweredBy:     !profile.HidePoweredBy,
	}
	if brand.Name == "" {
		brand.Name = config.From(ctx).App.Name
	}
	if primary := theme.Light["primary"]; strings.HasPrefix(primary, "#") {
		brand.Color = primary
	}
	if profile.LogoVersion != nil {
		url := "/branding/logo?v=" + *profile.LogoVersion
		brand.LogoURL = &url
	}
	if profile.DarkLogoVersion != nil {
		url := "/branding/logo-dark?v=" + *profile.DarkLogoVersion
		brand.DarkLogoURL = &url
	}
	if profile.FaviconVersion != nil {
		url := "/branding/favicon?v=" + *profile.FaviconVersion
		brand.FaviconURL = &url
	}

	return brand, nil
}

type storedImage struct {
	ContentType string `json:"content_type"`
	Data        string `json:"data"`
}

// StoreLogo keeps the logo in the database rather than on disk, so a container without a
// persistent volume keeps it across restarts...
func StoreLogo(ctx context.Context, contentType string, data []byte) error {
	return storeImage(ctx, logoKey, contentType, data, func(p *Profile, v *string) { p.LogoVersion = v })
}

func Logo(ctx context.Context) (string, []byte, bool, error) {
	return image(ctx, logoKey)
}

func RemoveLogo(ctx context.Context) error {
	return removeImage(ctx, logoKey, func(p *Profile) { p.LogoVersion = nil })
}

func StoreDarkLogo(ctx context.Context, contentType string, data []byte) error {
	return storeImage(ctx, darkLogoKey, contentType, data, func(p *Profile, v *string) { p.DarkLogoVersion = v })
}

func DarkLogo(ctx context.Context) (string, []byte, bool, error) {
	return image(ctx, darkLogoKey)
}

func RemoveDarkLogo(ctx context.Context) error {
	return removeImage(ctx, darkLogoKey, func(p *Profile) { p.DarkLogoVersion = nil })
}

func StoreFavicon(ctx context.Context, contentType string, data []byte) error {
	return storeImage(ctx, faviconKey, contentType, data, func(p *Profile, v *string) { p.FaviconVersion = v })
}

func Favicon(ctx context.Context) (string, []byte, bool, error) {
	return image(ctx, faviconKey)
}

func RemoveFavicon(ctx context.Context) error {
	return removeImage(ctx, faviconKey, func(p *Profile) { p.FaviconVersion = nil })
}

func storeImage(ctx context.Context, key, contentType string, data []byte, setVersion func(*Profile, *string)) error {
	err := settings.Put(ctx, key, storedImage{
		ContentType: contentType,
		Data:        base64.StdEncoding.EncodeToString(data),
	})
	if err != nil {
		return err
	}

	profile, err := CurrentProfile(ctx)
	if err != nil {
		return err
	}
	version := strings.ToLower(str.Random(8))
	setVersion(&profile, &version)

	return Save(ctx, profile)
}

// image returns a stored image's content type and bytes, with false when there is none.
func image(ctx context.Context, key string) (string, []byte, bool, error) {
	stored, found, err := settings.Get[storedImage](ctx, key)
	if err != nil || !found {
		return "", nil, false, err
	}

	data, err := base64.StdEncoding.DecodeString(stored.Data)
	if err != nil {
		return "", nil, false, nil
	}

	return stored.ContentType, data, true, nil
}

func removeImage(ctx context.Context, key string, clearVersion func(*Profile)) error {
	if err := settings.Forget(ctx, key); err != nil {
		return err
	}

	profile, err := CurrentProfile(ctx)
	if err != nil {
		return err
	}
	clearVersion(&profile)

	return Save(ctx, profile)
}

// Mail is the branding emails use. Email has no page to resolve a relative URL against, so the
// logo's is absolute.
type Mail struct {
	Name       string
	URL        string
	LogoURL    string
	Color      string
	ColorText  string
	Footer     string
	SupportURL string
}

func CurrentMail(ctx context.Context) (Mail, error) {
	brand, err := Current(ctx)
	if err != nil {
		return Mail{}, err
	}

	appURL := strings.TrimRight(config.From(ctx).App.URL, "/")
	mail := Mail{
		Name:      brand.Name,
		URL:       appURL,
		Color:     brand.Color,
		ColorText: contrastingText(brand.Color),
		Footer:    "© " + brand.Name + ". All rights reserved.",
	}
	if brand.LogoURL != nil {
		mail.LogoURL = appURL + *brand.LogoURL
	} else if logo := config.From(ctx).Mail.LogoURL; logo != "" {
		mail.LogoURL = logo
	}
	if brand.EmailFooter != nil && strings.TrimSpace(*brand.EmailFooter) != "" {
		mail.Footer = strings.TrimSpace(*brand.EmailFooter)
	}

	return mail, nil
}
