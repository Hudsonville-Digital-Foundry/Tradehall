// Package m365 keeps the Microsoft 365 tenants a business manages for its clients: how it reaches
// each one (a GDAP relationship and when it ends), and the subscriptions the client pays for, with
// their seats, terms, and renewal dates. A subscription's seats can drive the client's agreement,
// so the user count or a license add-on follows the seats from the next bill. Renewals and GDAP
// end dates send reminders, and clients see their licenses in the portal.
package m365

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/models"
	"tradehall/core/signals"
	"tradehall/core/tools"
)

const (
	// ViewPermission lets a person see tenants and their subscriptions.
	ViewPermission = "m365.tenants.view"
	// ManagePermission lets a person add, change, and remove tenants and subscriptions.
	ManagePermission = "m365.tenants.manage"
	portalTenants    = "m365.portal.tenants"
)

type M365 struct {
	core.Defaults
}

func New() *M365 {
	return &M365{}
}

func (*M365) Register(app *laravel.Registrar) error {
	app.Migrations(
		db.Migration{Name: "2026_12_09_530000_create_m365_tables", Run: createTables},
		db.Migration{Name: "2026_12_09_540000_add_m365_graph", Run: addGraphColumns},
	)
	app.Commands(&remindCommand{}, &syncCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("m365:remind").DailyAt("07:10").WithoutOverlapping()
		s.Command("m365:sync").DailyAt("06:20").WithoutOverlapping()
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/m365", index)
			route.Get("/m365/create", create)
			route.Get(ConsentPath, consented)
			route.Get("/m365/{tenant}/consent", consent)
			route.Post("/m365/{tenant}/syncs", storeSync)
			route.Post("/m365", store)
			route.Get("/m365/{tenant}", show)
			route.Get("/m365/{tenant}/edit", edit)
			route.Put("/m365/{tenant}", update)
			route.Delete("/m365/{tenant}", destroy)
			route.Post("/m365/{tenant}/subscriptions", storeSubscription)
			route.Put("/m365/{tenant}/subscriptions/{subscription}", updateSubscription)
			route.Delete("/m365/{tenant}/subscriptions/{subscription}", destroySubscription)
			route.Get("/clients/{client}/m365", clientTab)

			route.Get("/portal/m365", portalIndex)
		})
	})

	return nil
}

func (*M365) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "m365",
		Name:        "Microsoft 365",
		Version:     "0.1.0",
		Description: "Client Microsoft 365 tenants, GDAP access, and license subscriptions that drive agreement billing.",
	}
}

func (*M365) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See Microsoft 365 tenants and licenses", Resource: tenantResource.Type},
		{Key: ManagePermission, Label: "Add, change, and remove Microsoft 365 tenants and licenses", Resource: tenantResource.Type},
	}
}

func (*M365) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalTenants, Label: "See their Microsoft 365 licenses", Resource: tenantResource.Type}}
}

func (*M365) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Microsoft 365", Href: "/m365", Group: core.NavServices, Icon: "cloud", Order: 46, Permission: ViewPermission}}
}

func (*M365) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Microsoft 365", Href: "/portal/m365", Icon: "cloud", Order: 28, Permission: portalTenants, Check: portalHasTenants}}
}

func (*M365) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Microsoft 365", Path: "/clients/{client}/m365", Group: core.ClientServices, Order: 28, Permission: ViewPermission, Summary: tenantSummary, Optional: true}}
}

func (*M365) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "m365.create", Label: "New Microsoft 365 tenant", Href: "/m365/create", Icon: "cloud", Permission: ManagePermission}}
}

func (*M365) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 38, Permission: ViewPermission, Load: loadDashboard}}
}

func (*M365) Events() []catalog.Kind {
	return catalogKinds()
}

func (*M365) Signals() []signals.Kind {
	return []signals.Kind{
		{Key: "m365.renewal_due", Label: "A Microsoft 365 annual subscription nears renewal", Path: "/m365/{tenant_id}", Permission: ViewPermission, Quiet: true},
		{Key: "m365.gdap_expiring", Label: "A GDAP relationship with a client tenant nears its end", Path: "/m365/{tenant_id}", Permission: ViewPermission, Quiet: true},
	}
}

func (*M365) Tools() []tools.Tool {
	return allTools()
}

func (*M365) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "m365.tenants",
		Title: "Microsoft 365",
		Body:  "Your clients' Microsoft 365 tenants and the licenses they pay for. Tie a subscription to an agreement and its seats set what the client is billed. Tradehall reminds you before annual renewals and before GDAP access ends.",
		Try:   "Add a client's tenant and its licenses.",
		Href:  "/m365",
	}}
}

func (*M365) PortalTour() []core.TourStep {
	return []core.TourStep{{
		Key:   "m365.tenants",
		Title: "Microsoft 365",
		Body:  "The Microsoft 365 licenses we manage for you, how many are in use, and when each renews.",
		Href:  "/portal/m365",
	}}
}

// portalHasTenants shows the portal entry only to contacts whose client has a tenant to show.
func portalHasTenants(ctx context.Context, user *models.User) (bool, int, error) {
	visible, err := visibleTenants(ctx, user, portalTenants)
	if err != nil {
		return false, 0, err
	}
	exists, err := model.Query[Tenant]().Scope(visible).WhereEq("portal_visible", true).Exists(ctx)

	return exists, 0, err
}
