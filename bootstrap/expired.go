package bootstrap

import (
	"errors"
	"net/http"

	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"tradehall/core/audit"
)

// renderError sends an Inertia form whose session expired back to the form with a notice, instead of
// the 403 page Inertia would show in a modal over it. Every failure also keeps the audit log from
// recording the request as a change.
func renderError(r *web.Request, err error) *web.Response {
	// A refused or failed request changed nothing, so the audit log adds no line for it.
	audit.Unchanged(r)

	if errors.Is(err, middleware.ErrCSRFTokenMismatch) && r.Header.Get("X-Inertia") != "" {
		return web.Back().
			WithStatus(http.StatusSeeOther).
			With("status", "The page expired. Please try again.")
	}

	return nil
}
