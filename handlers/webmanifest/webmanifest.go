// Package webmanifest serves the web app manifest, which lets people add Tradehall to their phone's
// Home Screen as an app of its own, the way iPhones need it to get notifications.
package webmanifest

import (
	"encoding/json/v2"
	"net/http"

	"go.laravel.com/web"

	"tradehall/core/branding"
)

type icon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type,omitempty"`
	Purpose string `json:"purpose,omitempty"`
}

type manifest struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	ShortName       string `json:"short_name"`
	StartURL        string `json:"start_url"`
	Scope           string `json:"scope"`
	Display         string `json:"display"`
	ThemeColor      string `json:"theme_color,omitempty"`
	BackgroundColor string `json:"background_color"`
	Icons           []icon `json:"icons"`
}

func Show(r *web.Request) *web.Response {
	brand, err := branding.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	theme, err := branding.CurrentTheme(r)
	if err != nil {
		return web.Fail(err)
	}

	icons := []icon{
		{Src: "/icon-192.png", Sizes: "192x192", Type: "image/png"},
		{Src: "/icon-512.png", Sizes: "512x512", Type: "image/png"},
		{Src: "/icon-maskable-512.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
	}
	if brand.FaviconURL != nil {
		icons = []icon{{Src: *brand.FaviconURL, Sizes: "any"}}
	}

	body, err := json.Marshal(manifest{
		ID:              "/",
		Name:            brand.Name,
		ShortName:       brand.Name,
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		ThemeColor:      theme.Light["sidebar"],
		BackgroundColor: "#ffffff",
		Icons:           icons,
	})
	if err != nil {
		return web.Fail(err)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {"application/manifest+json"},
			"Cache-Control":          {"public, max-age=3600"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: body,
	}
}
