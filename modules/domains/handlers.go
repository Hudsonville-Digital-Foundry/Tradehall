package domains

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/models"
)

// row is a domain as lists show it, without its DNS records.
func row(domain Domain, today date.Date) map[string]any {
	out := map[string]any{
		"id": domain.ID, "name": domain.Name, "registrar": domain.Registrar, "status": domain.Status,
		"expires_on": domain.ExpiresOn, "auto_renew": domain.AutoRenew, "locked": domain.Locked,
		"zone_status": domain.ZoneStatus, "name_servers": domain.NameServers.V, "account_name": domain.AccountName,
		"missing_since": domain.MissingSince, "portal_visible": domain.PortalVisible, "client": nil, "days_left": nil,
	}
	if domain.Client != nil {
		out["client"] = map[string]any{"id": domain.Client.ID, "name": domain.Client.Name}
	}
	if left, ok := domain.DaysLeft(today); ok {
		out["days_left"] = left
	}

	return out
}

var views = []string{"all", "renewals", "unassigned", "missing"}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}

	view := r.URL.Query().Get("view")
	if !slices.Contains(views, view) {
		view = "all"
	}
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	today := date.Today(r)

	query := model.Query[Domain]().With("client")
	switch view {
	case "renewals":
		query = query.WhereNotNull("expires_on").WhereNull("missing_since").
			Where("expires_on", "<=", today.AddDays(renewalWindow)).OrderBy("expires_on")
	case "unassigned":
		query = query.WhereNull("client_id").WhereNull("missing_since").OrderBy("name")
	case "missing":
		query = query.WhereNotNull("missing_since").OrderBy("name")
	default:
		query = query.OrderBy("name")
	}
	if search != "" {
		query = query.WhereLike("name", "%"+search+"%", false)
	}
	found, err := query.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(found))
	for i, domain := range found {
		rows[i] = row(domain, today)
	}

	counts := map[string]int{}
	for _, v := range views {
		q := model.Query[Domain]()
		switch v {
		case "renewals":
			q = q.WhereNotNull("expires_on").WhereNull("missing_since").Where("expires_on", "<=", today.AddDays(renewalWindow))
		case "unassigned":
			q = q.WhereNull("client_id").WhereNull("missing_since")
		case "missing":
			q = q.WhereNotNull("missing_since")
		}
		if counts[v], err = q.Count(r); err != nil {
			return web.Fail(err)
		}
	}

	connected, err := model.Query[Connection]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Domains/Index", inertia.Props{
		"domains": rows, "view": view, "q": search, "counts": counts,
		"connected": connected, "can_manage": canManage,
	})
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	domain, err := model.FromRoute[Domain](r, "domain")
	if err != nil {
		return web.Fail(err)
	}
	if domain.ClientID != nil {
		client, err := model.Find[models.Client](r, *domain.ClientID)
		if err != nil {
			return web.Fail(err)
		}
		domain.Client = &client
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	clients := []map[string]any{}
	if canManage {
		all, err := model.Query[models.Client]().OrderBy("name").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, client := range all {
			clients = append(clients, map[string]any{"id": client.ID, "name": client.Name})
		}
	}
	customFields, err := fields.PanelFor(r, user, "domain", domain.ID)
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	var left any
	if n, ok := domain.DaysLeft(today); ok {
		left = n
	}

	return inertia.Render("Domains/Show", inertia.Props{
		"domain": domain, "days_left": left, "clients": clients, "can_manage": canManage,
		"custom_fields": customFields, "sections": portalSections,
	})
}

// DomainChanges is the domain page's form.
type DomainChanges struct {
	ClientID      *int64   `json:"client_id"`
	PortalVisible bool     `json:"portal_visible"`
	PortalFields  []string `json:"portal_fields"`
	Registrant    string   `json:"registrant"`
	Notes         string   `json:"notes"`
	// ExpiresOn is the renewal date for a domain registered outside Cloudflare, which no sync reads.
	ExpiresOn string `json:"expires_on"`
}

func (f *DomainChanges) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, model.Exists[models.Client]()),
		rule.Field(&f.Registrant, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(5000)),
		rule.Field(&f.ExpiresOn, rule.Max(10)),
	)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	domain, err := model.FromRoute[Domain](r, "domain")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[DomainChanges]()
	if err != nil {
		return web.Fail(err)
	}
	chosen := []string{}
	for _, section := range form.PortalFields {
		if !slices.Contains(portalSections, section) {
			return web.Invalid("portal_fields", "Choose from registration, security, nameservers, and DNS.")
		}
		if !slices.Contains(chosen, section) {
			chosen = append(chosen, section)
		}
	}
	values := db.Values{
		"portal_fields": db.NewJSON(chosen), "registrant": nullable(strings.TrimSpace(form.Registrant)),
		"notes": nullable(strings.TrimSpace(form.Notes)), "updated_at": time.Now(),
	}
	if domain.Registrar != Cloudflare {
		values["expires_on"] = nil
		if text := strings.TrimSpace(form.ExpiresOn); text != "" {
			expires, err := date.Parse(text)
			if err != nil {
				return web.Invalid("expires_on", "Enter the renewal date as YYYY-MM-DD.")
			}
			values["expires_on"] = expires
		}
	}
	if err := model.Update(r, &domain, values); err != nil {
		return web.Fail(err)
	}
	if _, err := Assign(r, domain, form.ClientID, form.PortalVisible, user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Domain saved.")

	return web.Redirect(domainPath(domain))
}

// destroy forgets a domain, such as one transferred away. A sync adds it back if it's still in a
// connected account.
func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	domain, err := model.FromRoute[Domain](r, "domain")
	if err != nil {
		return web.Fail(err)
	}
	if err := fields.Forget(r, "domain", domain.ID); err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &domain); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", domain.Name+" removed.")

	return web.Redirect("/domains")
}

func syncAll(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	queued, err := QueueAll(r, "manual", &user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if len(queued) == 0 {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	inertia.Flash(r, "toast", "Syncing with Cloudflare. Refresh in a minute to see changes.")

	return web.Back()
}

func clientTab(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ViewPermission); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Domain]().WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	rows := make([]map[string]any, len(found))
	for i, domain := range found {
		rows[i] = row(domain, today)
	}

	return inertia.Render("Domains/ClientTab", inertia.Props{"client": client, "domains": rows})
}
