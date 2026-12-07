// Package sentemails is Settings > Sent email: every email Tradehall sent, logged, or failed to
// send in the last 30 days, and a preview of each.
package sentemails

import (
	"net/url"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/models"
)

type Filters struct {
	Search string `json:"search"`
	Status string `json:"status"`
}

// Row is one email in the list.
type Row struct {
	ID        int64     `json:"id"`
	Status    string    `json:"status"`
	To        string    `json:"to"`
	Subject   string    `json:"subject"`
	CreatedAt time.Time `json:"created_at"`
}

func Index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Email); err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	search := strings.TrimSpace(filters.Search)

	query := model.Query[models.SentEmail]()
	if search != "" {
		pattern := "%" + search + "%"
		query = query.WhereGroup(func(q *model.Builder[models.SentEmail]) *model.Builder[models.SentEmail] {
			return q.WhereLike("subject", pattern, false).
				OrWhereLike("to_addresses", pattern, false).
				OrWhereLike("cc_addresses", pattern, false)
		})
	}
	switch filters.Status {
	case mailers.Sent, mailers.Logged, mailers.Failed:
		query = query.WhereEq("status", filters.Status)
	default:
		filters.Status = ""
	}

	emails, err := query.OrderByDesc("id").SimplePaginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	rows := emails.Map(func(email models.SentEmail) Row {
		return Row{ID: email.ID, Status: email.Status, To: email.To, Subject: email.Subject, CreatedAt: email.CreatedAt}
	})

	return inertia.Render("Settings/SentEmail/Index", inertia.Props{
		"emails":    rows.Appends(url.Values{"search": {search}, "status": {filters.Status}}),
		"filters":   Filters{Search: search, Status: filters.Status},
		"held":      mailers.Held(r),
		"keep_days": mailers.KeepDays,
	})
}

func Show(r *web.Request) *web.Response {
	email, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/SentEmail/Show", inertia.Props{
		"email":    email,
		"has_html": email.HTML != nil,
		"held":     mailers.Held(r),
	})
}

// Body is the email's HTML for the preview frame. The policy keeps scripts, forms, and anything
// else the email might try from running, and lets only this app frame it.
func Body(r *web.Request) *web.Response {
	email, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if email.HTML == nil {
		return web.Fail(&web.Error{Status: 404})
	}

	return web.HTML(*email.HTML).
		WithHeader("Content-Security-Policy",
			"sandbox allow-popups allow-popups-to-escape-sandbox; default-src 'none'; img-src * data: cid:; "+
				"style-src 'unsafe-inline' *; font-src * data:; frame-ancestors 'self'").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Cache-Control", "private, no-store")
}

func find(r *web.Request) (models.SentEmail, error) {
	if err := access.Authorize(r, models.CurrentUser(r), access.Email); err != nil {
		return models.SentEmail{}, err
	}

	return model.FromRoute[models.SentEmail](r, "email")
}
