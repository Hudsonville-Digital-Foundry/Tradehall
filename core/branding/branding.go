// Package branding is how the installation presents itself: its name, logo, and colour, on staff
// pages, the client portal, and the login page.
//
// This is the start of white labelling. Everything a client sees should read its name and look
// from here rather than from APP_NAME or hard-coded copy.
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
	profileKey = "branding.profile"
	logoKey    = "branding.logo"
)

// DefaultColor is the accent colour when none is set: Tailwind's amber-700, the colour Tradehall
// shipped with.
const DefaultColor = "#b45309"

type Profile struct {
	// Name is the business name. Empty means the app's configured name.
	Name           string  `json:"name"`
	Color          *string `json:"color"`
	SupportEmail   *string `json:"support_email"`
	SupportPhone   *string `json:"support_phone"`
	PortalWelcome  *string `json:"portal_welcome"`
	HidePoweredBy  bool    `json:"hide_powered_by"`
	// LogoVersion changes with each upload, so browsers fetch a replaced logo instead of a cached one.
	LogoVersion *string `json:"logo_version"`
}

// Brand is the branding pages and emails use, with defaults filled in.
type Brand struct {
	Name          string  `json:"name"`
	Color         string  `json:"color"`
	LogoURL       *string `json:"logo_url"`
	SupportEmail  *string `json:"support_email"`
	SupportPhone  *string `json:"support_phone"`
	PortalWelcome *string `json:"portal_welcome"`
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

	brand := Brand{
		Name:          strings.TrimSpace(profile.Name),
		Color:         DefaultColor,
		SupportEmail:  profile.SupportEmail,
		SupportPhone:  profile.SupportPhone,
		PortalWelcome: profile.PortalWelcome,
		PoweredBy:     !profile.HidePoweredBy,
	}
	if brand.Name == "" {
		brand.Name = config.From(ctx).App.Name
	}
	if profile.Color != nil {
		brand.Color = *profile.Color
	}
	if profile.LogoVersion != nil {
		url := "/branding/logo?v=" + *profile.LogoVersion
		brand.LogoURL = &url
	}

	return brand, nil
}

type storedLogo struct {
	ContentType string `json:"content_type"`
	Data        string `json:"data"`
}

// StoreLogo keeps the logo in the database rather than on disk, so a container without a
// persistent volume keeps it across restarts...
func StoreLogo(ctx context.Context, contentType string, data []byte) error {
	err := settings.Put(ctx, logoKey, storedLogo{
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
	profile.LogoVersion = &version

	return Save(ctx, profile)
}

// Logo returns the stored logo's content type and bytes, with false when there is none.
func Logo(ctx context.Context) (string, []byte, bool, error) {
	logo, found, err := settings.Get[storedLogo](ctx, logoKey)
	if err != nil || !found {
		return "", nil, false, err
	}

	data, err := base64.StdEncoding.DecodeString(logo.Data)
	if err != nil {
		return "", nil, false, nil
	}

	return logo.ContentType, data, true, nil
}

func RemoveLogo(ctx context.Context) error {
	if err := settings.Forget(ctx, logoKey); err != nil {
		return err
	}

	profile, err := CurrentProfile(ctx)
	if err != nil {
		return err
	}
	profile.LogoVersion = nil

	return Save(ctx, profile)
}
