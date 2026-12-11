// Package domains shows staff and clients the domains a business manages in Cloudflare: each
// domain's registration with Cloudflare Registrar (expiry, auto-renew, transfer lock, WHOIS
// privacy) and its Cloudflare zone (nameservers, SSL mode, DNSSEC, DNS records). Domains registered
// at Namecheap, for TLDs Cloudflare Registrar doesn't offer, sync from a Namecheap account connected
// on Settings > Integrations, with each TLD's renewal price as the domain's renewal cost.
//
// Owners connect one or more Cloudflare accounts with read-only API tokens in Settings > Domains.
// A scheduled sync reads every account, staff assign domains to clients, and each client sees
// its own domains in the portal, showing only the sections staff chose. Renewal reminders fire
// catalog events and agent signals, and sync runs show on the monitoring page.
package domains

import (
	"context"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/fields"
	"tradehall/core/integrations"
	"tradehall/core/models"
	"tradehall/core/runs"
	"tradehall/core/signals"
	"tradehall/core/tools"
	"tradehall/modules/cloudflare"
)

const (
	// ViewPermission lets a person see every domain.
	ViewPermission = "domains.domains.view"
	// ManagePermission lets a person connect Cloudflare accounts, sync, assign domains to clients,
	// and choose what clients see.
	ManagePermission = "domains.domains.manage"
	portalDomains    = "domains.portal.domains"
)

type Domains struct {
	core.Defaults
}

func New() *Domains {
	return &Domains{}
}

func (*Domains) Register(app *laravel.Registrar) error {
	app.Migrations(
		db.Migration{Name: "2026_12_06_400000_create_domains_tables", Run: createDomainTables},
		db.Migration{Name: "2026_12_10_400000_add_domain_exclusions", Run: addDomainExclusions},
		db.Migration{Name: "2026_12_10_410000_create_namecheap_syncs", Run: createNamecheapSyncs},
	)
	app.Jobs(SyncDomains{}, SyncNamecheap{})
	app.Listeners(
		laravel.Listen(publishFound),
		laravel.Listen(publishChanged),
		laravel.Listen(publishExpiring),
		laravel.Listen(publishExpired),
		laravel.Listen(publishRenewed),
		laravel.Listen(publishAssigned),
		laravel.Listen(signalExpiring),
		laravel.Listen(signalExpired),
		laravel.Listen(recordAssigned),
		laravel.Listen(syncConnected),
	)
	app.Commands(&syncCommand{}, &remindCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("domains:sync").Cron("20 */6 * * *").WithoutOverlapping()
		s.Command("domains:remind").DailyAt("07:00").WithoutOverlapping()
	})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/domains", index)
			route.Get("/domains/{domain}", show)
			route.Put("/domains/{domain}", update)
			route.Delete("/domains/{domain}", destroy)
			route.Post("/domains/{domain}/exclusion", exclude)
			route.Delete("/domains/{domain}/exclusion", include)
			route.Post("/domain-syncs", syncAll)
			route.Get("/clients/{client}/domains", clientTab)

			route.Get("/portal/domains", portalIndex)
			route.Get("/portal/domains/{domain}", portalShow)

			route.Get("/settings/domains", editSettings)
			route.Put("/settings/domains", updateSettings)
			route.Post("/settings/domains/connections/{connection}/syncs", syncConnection)
			route.Post("/settings/domains/namecheap/syncs", syncNamecheap)
		})
	})

	return nil
}

func (*Domains) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "domains",
		Name:        "Domains",
		Version:     "0.1.0",
		Description: "Client domains from Cloudflare Registrar, Namecheap, and Cloudflare DNS, with renewal reminders and a portal view.",
	}
}

func (*Domains) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See domains", Resource: domainResource.Type},
		{Key: ManagePermission, Label: "Connect Cloudflare, assign domains, and choose what clients see", Resource: domainResource.Type},
	}
}

func (*Domains) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Domains", Href: "/domains", Group: core.NavServices, Icon: "globe", Order: 50, Permission: ViewPermission}}
}

func (*Domains) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Domains", Href: "/portal/domains", Icon: "globe", Order: 28, Permission: portalDomains, Check: portalHasDomains}}
}

func (*Domains) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalDomains, Label: "See the domains staff share with them", Resource: domainResource.Type}}
}

func (*Domains) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Domains", Path: "/clients/{client}/domains", Group: core.ClientServices, Order: 28, Permission: ViewPermission, Summary: domainSummary, Optional: true}}
}

func (*Domains) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Domains",
		Href:        "/settings/domains",
		Description: "Renewal reminders and billing, and what clients see of their domains by default.",
		Group:       core.Services,
		Permission:  ManagePermission,
		Keywords:    []string{"renewals", "registrar", "dns"},
	}}
}

func (*Domains) Integrations() []integrations.Integration {
	return []integrations.Integration{namecheapIntegration()}
}

func (*Domains) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 37, Permission: ViewPermission, Load: loadDashboard}}
}

func (*Domains) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Domains) Signals() []signals.Kind {
	return []signals.Kind{
		{Key: "domains.domain_expiring", Label: "A domain that won't auto-renew nears its expiry date", Path: "/domains/{domain_id}", Permission: ViewPermission, Quiet: true},
		{Key: "domains.domain_expired", Label: "A domain expires", Path: "/domains/{domain_id}", Permission: ViewPermission},
	}
}

func (*Domains) Tools() []tools.Tool {
	return allTools()
}

func (*Domains) Runs() []runs.Source {
	return runSources()
}

func (*Domains) CustomFields() []fields.Entity {
	return []fields.Entity{{
		Key: "domain", Label: "Domains", Module: "domains", Table: "domains",
		ViewPermission: ViewPermission, EditPermission: ManagePermission, Portal: true,
		Find: fields.FindModel(func(domain Domain) *int64 { return domain.ClientID }),
	}}
}

// portalHasDomains shows the portal entry only to contacts whose client has a visible domain.
func portalHasDomains(ctx context.Context, user *models.User) (bool, int, error) {
	visible, err := visibleDomains(ctx, user, portalDomains)
	if err != nil {
		return false, 0, err
	}
	exists, err := model.Query[Domain]().Scope(visible).Scope(managed).WhereEq("portal_visible", true).Exists(ctx)

	return exists, 0, err
}

// Assign gives a domain to a client, or takes it away with a nil clientID, and sets whether the
// client sees it in the portal.
func Assign(ctx context.Context, domain Domain, clientID *int64, portalVisible bool, by *models.User) (Domain, error) {
	previous := domain.ClientID
	if clientID == nil {
		portalVisible = false
	}
	if err := model.Update(ctx, &domain, db.Values{"client_id": clientID, "portal_visible": portalVisible, "updated_at": time.Now()}); err != nil {
		return domain, err
	}
	updated, err := model.Find[Domain](ctx, domain.ID)
	if err != nil {
		return updated, err
	}
	moved := clientID != nil && (previous == nil || *previous != *clientID)
	if moved {
		if err := event.Dispatch(ctx, DomainAssigned{Domain: updated, By: by.ID, Previous: previous}); err != nil {
			return updated, err
		}
	}

	return updated, nil
}

// Exclude takes a domain out of Tradehall's care: later syncs leave it as it is, and it gets no
// reminders, renewal billing, dashboard entry, or portal page. by is nil for the system.
func Exclude(ctx context.Context, domain Domain, by *int64) (Domain, error) {
	if domain.ExcludedAt != nil {
		return domain, nil
	}
	if err := model.Update(ctx, &domain, db.Values{"excluded_at": time.Now(), "excluded_by": by, "updated_at": time.Now()}); err != nil {
		return domain, err
	}

	return model.Find[Domain](ctx, domain.ID)
}

// Include puts an excluded domain back in Tradehall's care. The next sync brings it up to date.
func Include(ctx context.Context, domain Domain) (Domain, error) {
	if domain.ExcludedAt == nil {
		return domain, nil
	}
	if err := model.Update(ctx, &domain, db.Values{"excluded_at": nil, "excluded_by": nil, "updated_at": time.Now()}); err != nil {
		return domain, err
	}

	return model.Find[Domain](ctx, domain.ID)
}

func domainPath(domain Domain) string {
	return fmt.Sprintf("/domains/%d", domain.ID)
}

// syncConnected reads a newly connected Cloudflare token's domains at once.
func syncConnected(ctx context.Context, e cloudflare.ConnectionAdded) error {
	_, err := QueueSync(ctx, e.Connection, "connected", e.By)

	return err
}
