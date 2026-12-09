// Package portalaccess is Settings > Portal access: who among a client's contacts can open each
// part of the portal.
package portalaccess

import (
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
)

func Index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}
	areas, err := core.PortalAccess(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/PortalAccess", inertia.Props{"areas": areas})
}

// Choices are the form's choices: who, each "key=who", and the keys whose access reaches
// sub-brands.
type Choices struct {
	Access    []string `json:"access"`
	SubBrands []string `json:"sub_brands"`
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Roles); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Choices]()
	if err != nil {
		return web.Fail(err)
	}

	for _, choice := range form.Access {
		key, who, found := strings.Cut(choice, "=")
		if !found {
			return web.Invalid("access", "Choose who can open each part of the portal.")
		}
		if who == access.Custom {
			continue
		}
		ok, err := core.SetPortalAccess(r, key, who, slices.Contains(form.SubBrands, key))
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			return web.Invalid("access", "Choose who can open each part of the portal.")
		}
	}
	inertia.Flash(r, "toast", "Portal access saved.")

	return web.Back()
}
