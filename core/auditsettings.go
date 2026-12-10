package core

import (
	"net/http"
	"path"
	"strings"

	"go.laravel.com/web"

	"tradehall/core/audit"
	"tradehall/core/models"
)

// AuditRequests notes who is signed in to every request that changes something, and from where,
// for the audit log, and logs a staff change to a settings page that didn't log one of its own,
// naming the page it was made on.
type AuditRequests struct{}

// unaudited are the settings requests that change nothing worth logging: tests and syncs of a
// connection, a texted sign-in code, and a person's own keyboard shortcuts.
var unaudited = []string{"test", "tests", "check", "checks", "syncs", "text", "import"}

func (AuditRequests) Handle(r *web.Request, next web.Next) *web.Response {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return next(r)
	}
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}

	ctx, recorded := audit.Tracked(r, user, r.IP())
	r = r.WithContext(ctx)
	res := next(r)

	page := r.URL.Path
	if !user.IsStaff() || !strings.HasPrefix(page, "/settings/") || page == "/settings/shortcuts" || recorded() ||
		res.Cause() != nil || res.Status >= 400 {
		return res
	}
	for _, skip := range unaudited {
		if path.Base(page) == skip {
			return res
		}
	}

	if err := audit.Record(r, audit.Change{
		Action:  "settings.changed",
		Summary: verb(r.Method) + " " + settingsPageName(r, page),
		Details: map[string]any{"method": r.Method, "path": page},
	}); err != nil {
		return web.Fail(err)
	}

	return res
}

func verb(method string) string {
	switch method {
	case http.MethodPost:
		return "Added to"
	case http.MethodDelete:
		return "Removed from"
	default:
		return "Changed"
	}
}

// settingsPageName is the name of the settings page path belongs to, such as "Settings > Email",
// from the longest page address it starts with.
func settingsPageName(r *web.Request, page string) string {
	sections := coreSettings()
	for _, module := range RegistryFrom(r).Modules() {
		sections = append(sections, module.Settings()...)
	}

	best := ""
	label := ""
	for _, section := range sections {
		if (page == section.Href || strings.HasPrefix(page, section.Href+"/")) && len(section.Href) > len(best) {
			best, label = section.Href, section.Label
		}
	}
	if label == "" {
		label = strings.TrimPrefix(page, "/settings/")
	}

	return "Settings > " + label
}
