// Package workspace keeps the Google Workspace accounts a business manages for its clients: the
// subscriptions the client pays Google for, with their seats, plans, and renewal dates. A
// subscription's seats can drive the client's agreement, so the user count or a license add-on
// follows the seats from the next bill. Through a service account with domain-wide delegation it
// reads each account's users, licenses, and 2-Step Verification, read-only, and clients see their
// licenses in the portal.
package workspace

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
	// ViewPermission lets a person see Workspace accounts and their subscriptions.
	ViewPermission = "workspace.customers.view"
	// ManagePermission lets a person add, change, and remove Workspace accounts and subscriptions.
	ManagePermission = "workspace.customers.manage"
	portalCustomers  = "workspace.portal.customers"
)

type Workspace struct {
	core.Defaults
}

func New() *Workspace {
	return &Workspace{}
}

func (*Workspace) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_10_560000_create_workspace_tables", Run: createTables})
	app.Commands(&remindCommand{}, &syncCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("workspace:remind").DailyAt("07:15").WithoutOverlapping()
		s.Command("workspace:sync").DailyAt("06:25").WithoutOverlapping()
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/workspace", index)
			route.Get("/workspace/create", create)
			route.Post("/workspace", store)
			route.Get("/workspace/{customer}", show)
			route.Get("/workspace/{customer}/edit", edit)
			route.Put("/workspace/{customer}", update)
			route.Delete("/workspace/{customer}", destroy)
			route.Post("/workspace/{customer}/syncs", storeSync)
			route.Post("/workspace/{customer}/subscriptions", storeSubscription)
			route.Put("/workspace/{customer}/subscriptions/{subscription}", updateSubscription)
			route.Delete("/workspace/{customer}/subscriptions/{subscription}", destroySubscription)
			route.Get("/clients/{client}/workspace", clientTab)

			route.Get("/portal/workspace", portalIndex)
		})
	})

	return nil
}

func (*Workspace) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "workspace",
		Name:        "Google Workspace",
		Version:     "0.1.0",
		Description: "Client Google Workspace accounts, license subscriptions that drive agreement billing, and a read-only sync of users and 2-Step Verification.",
	}
}

func (*Workspace) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See Google Workspace accounts and licenses", Resource: customerResource.Type},
		{Key: ManagePermission, Label: "Add, change, and remove Google Workspace accounts and licenses", Resource: customerResource.Type},
	}
}

func (*Workspace) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalCustomers, Label: "See their Google Workspace licenses", Resource: customerResource.Type}}
}

func (*Workspace) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Google Workspace", Href: "/workspace", Group: core.NavServices, Icon: "mail", Order: 46, Permission: ViewPermission}}
}

func (*Workspace) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Google Workspace", Href: "/portal/workspace", Icon: "mail", Order: 28, Permission: portalCustomers, Check: portalHasCustomers}}
}

func (*Workspace) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Google Workspace", Path: "/clients/{client}/workspace", Group: core.ClientServices, Order: 28, Permission: ViewPermission, Summary: customerSummary, Optional: true}}
}

func (*Workspace) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "workspace.create", Label: "New Google Workspace account", Href: "/workspace/create", Icon: "mail", Permission: ManagePermission}}
}

func (*Workspace) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 38, Permission: ViewPermission, Load: loadDashboard}}
}

func (*Workspace) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Workspace) Signals() []signals.Kind {
	return []signals.Kind{{Key: "workspace.renewal_due", Label: "A Google Workspace annual plan nears renewal", Path: "/workspace/{customer_id}", Permission: ViewPermission, Quiet: true}}
}

func (*Workspace) Tools() []tools.Tool {
	return allTools()
}

func (*Workspace) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "workspace.customers",
		Title: "Google Workspace",
		Body:  "Your clients' Google Workspace accounts and the licenses they pay for. Tie a subscription to an agreement and its seats set what the client is billed. Connected accounts show who still lacks 2-Step Verification.",
		Try:   "Add a client's Workspace account and its licenses.",
		Href:  "/workspace",
	}}
}

func (*Workspace) PortalTour() []core.TourStep {
	return []core.TourStep{{
		Key:   "workspace.customers",
		Title: "Google Workspace",
		Body:  "The Google Workspace licenses we manage for you, how many are in use, and when each renews.",
		Href:  "/portal/workspace",
	}}
}

// portalHasCustomers shows the portal entry only to contacts whose client has an account to show.
func portalHasCustomers(ctx context.Context, user *models.User) (bool, int, error) {
	visible, err := visibleCustomers(ctx, user, portalCustomers)
	if err != nil {
		return false, 0, err
	}
	exists, err := model.Query[Customer]().Scope(visible).WhereEq("portal_visible", true).Exists(ctx)

	return exists, 0, err
}
