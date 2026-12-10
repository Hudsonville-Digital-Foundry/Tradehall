package domains

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/models"
)

// portalView is a domain as its client sees it: its name and only the sections staff chose. It
// never carries the Cloudflare account, staff notes, or TXT record values, which often hold
// verification codes and keys.
func portalView(domain Domain, today date.Date) map[string]any {
	view := map[string]any{"id": domain.ID, "name": domain.Name, "sections": domain.PortalFields.V}
	if domain.Shows(ShowRegistration) {
		view["registration"] = map[string]any{
			"managed_here": domain.Registrar == Cloudflare, "status": domain.Status,
			"registered_on": domain.RegisteredOn, "expires_on": domain.ExpiresOn, "auto_renew": domain.AutoRenew,
			"registrant": domain.Registrant,
		}
		if left, ok := domain.DaysLeft(today); ok {
			view["days_left"] = left
		}
	}
	if domain.Shows(ShowSecurity) {
		view["security"] = map[string]any{
			"locked": domain.Locked, "privacy_mode": domain.PrivacyMode, "ssl_mode": domain.SSLMode, "dnssec": domain.DNSSEC,
		}
	}
	if domain.Shows(ShowNameservers) {
		view["name_servers"] = domain.NameServers.V
	}
	if domain.Shows(ShowDNS) {
		records := make([]map[string]any, len(domain.DNSRecords.V))
		for i, record := range domain.DNSRecords.V {
			var content any = record.Content
			if record.Type == "TXT" {
				content = nil
			}
			records[i] = map[string]any{"type": record.Type, "name": record.Name, "content": content, "proxied": record.Proxied}
		}
		view["dns_records"] = records
	}

	return view
}

// portalDomain loads the route's domain when the signed-in contact's client may see it.
func portalDomain(r *web.Request) (Domain, *web.Response) {
	domain, err := model.FromRoute[Domain](r, "domain")
	if err != nil {
		return domain, web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.IsStaff() || !domain.PortalVisible || domain.ExcludedAt != nil {
		return domain, web.Abort(http.StatusNotFound)
	}
	if err := access.AuthorizeRecord(r, user, portalDomains, domainRecord(domain)); err != nil {
		return domain, web.Fail(err)
	}

	return domain, nil
}

func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalDomains); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleDomains(r, user, portalDomains)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Domain]().Scope(visible).Scope(managed).WhereEq("portal_visible", true).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	list := make([]map[string]any, len(found))
	for i, domain := range found {
		list[i] = portalView(domain, today)
		delete(list[i], "dns_records")
	}

	return inertia.Render("Domains/Portal/Index", inertia.Props{"domains": list})
}

func portalShow(r *web.Request) *web.Response {
	domain, failed := portalDomain(r)
	if failed != nil {
		return failed
	}
	customFields, err := fields.PortalPanelFor(r, "domain", domain.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Domains/Portal/Show", inertia.Props{"domain": portalView(domain, date.Today(r)), "custom_fields": customFields})
}
