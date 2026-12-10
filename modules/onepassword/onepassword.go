// Package onepassword keeps the 1Password accounts a business pays for and runs for its clients:
// the seats paid for, what one costs, and which agreement bills them, so the client's agreement
// can follow the seats from the next bill. Through an OAuth application in each client's account
// it reads who has access, read-only, through the 1Password Users API (Business and Enterprise).
package onepassword

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/tools"
)

const (
	// ViewPermission lets a person see 1Password accounts, their seats, and their users.
	ViewPermission = "onepassword.accounts.view"
	// ManagePermission lets a person add, change, sync, and remove 1Password accounts.
	ManagePermission = "onepassword.accounts.manage"
)

type OnePassword struct {
	core.Defaults
}

func New() *OnePassword {
	return &OnePassword{}
}

func (*OnePassword) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_10_800000_create_onepassword_tables", Run: createTables})
	app.Commands(&syncCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("onepassword:sync").DailyAt("06:35").WithoutOverlapping()
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/1password", index)
			route.Get("/1password/create", create)
			route.Post("/1password", store)
			route.Get("/1password/{account}", show)
			route.Get("/1password/{account}/edit", edit)
			route.Put("/1password/{account}", update)
			route.Delete("/1password/{account}", destroy)
			route.Post("/1password/{account}/syncs", storeSync)
			route.Get("/clients/{client}/1password", clientTab)
		})
	})

	return nil
}

func (*OnePassword) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "onepassword",
		Name:        "1Password",
		Version:     "0.1.0",
		Description: "Client 1Password accounts, seats that drive agreement billing, and a read-only sync of who has access.",
	}
}

func (*OnePassword) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See 1Password accounts, seats, and users", Resource: accountResource.Type},
		{Key: ManagePermission, Label: "Add, change, sync, and remove 1Password accounts", Resource: accountResource.Type},
	}
}

func (*OnePassword) EncryptedColumns() []core.EncryptedColumn {
	return []core.EncryptedColumn{{Table: "onepassword_accounts", Column: "client_secret"}}
}

func (*OnePassword) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "1Password", Href: "/1password", Group: core.NavServices, Icon: "key-round", Order: 46, Permission: ViewPermission}}
}

func (*OnePassword) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "1Password", Path: "/clients/{client}/1password", Group: core.ClientServices, Order: 29, Permission: ViewPermission, Summary: accountSummary, Optional: true}}
}

func (*OnePassword) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "onepassword.create", Label: "New 1Password account", Href: "/1password/create", Icon: "key-round", Permission: ManagePermission}}
}

func (*OnePassword) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 38, Permission: ViewPermission, Load: loadDashboard}}
}

func (*OnePassword) Events() []catalog.Kind {
	return catalogKinds()
}

func (*OnePassword) Tools() []tools.Tool {
	return allTools()
}

func (*OnePassword) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "onepassword.accounts",
		Title: "1Password",
		Body:  "The 1Password accounts you pay for on your clients' behalf. Tie one to an agreement and its seats set what the client is billed. Connected accounts sync who has access every morning.",
		Try:   "Add a client's 1Password account and its seats.",
		Href:  "/1password",
	}}
}
