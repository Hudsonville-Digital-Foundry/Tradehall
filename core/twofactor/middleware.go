package twofactor

import (
	"strings"

	"go.laravel.com/web"

	"tradehall/core/impersonation"
	"tradehall/core/models"
)

// SetupPath is where a user sets up two-factor, and where Enforce sends them.
const SetupPath = "/settings/two-factor"

// Enforce sends a signed-in user whose role requires two-factor to set it up before they can use
// anything else, unless they signed in through a provider trusted to ask for a second factor.
type Enforce struct{}

func (Enforce) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	// Staff viewing as a contact already passed their own two-factor, and can't set up the contact's.
	if _, viewing := impersonation.Current(r); user == nil || user.HasTwoFactor() || viewing || exempt(r.URL.Path) || ProviderVerified(r) {
		return next(r)
	}

	required, err := Required(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if !required {
		return next(r)
	}

	return web.Redirect(SetupPath)
}

func exempt(path string) bool {
	if path == SetupPath || strings.HasPrefix(path, SetupPath+"/") {
		return true
	}

	switch path {
	case "/logout", "/branding/logo", "/branding/logo-dark", "/up":
		return true
	}

	return false
}
