package settings

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Index is the settings menu. On a phone it is the page itself; on wider screens every settings
// page shows the same menu beside it.
func Index(r *web.Request) *web.Response {
	return inertia.Render("Settings/Index")
}
