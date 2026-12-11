// Package assets keeps the equipment a business looks after for its clients, and the sites (offices,
// shops) where it lives: what each thing is, its serial, who uses it, and when its warranty ends.
// Assets can be entered by hand or imported from a spreadsheet, warranties send reminders, and
// clients see their equipment in the portal. It never stores passwords.
package assets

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
	// ViewPermission lets a person see clients' sites and assets.
	ViewPermission = "assets.assets.view"
	// ManagePermission lets a person add, change, import, and remove sites and assets.
	ManagePermission = "assets.assets.manage"
	portalAssets     = "assets.portal.assets"
)

type Assets struct {
	core.Defaults
}

func New() *Assets {
	return &Assets{}
}

func (*Assets) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_09_550000_create_assets_tables", Run: createTables})
	app.Commands(&remindCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("assets:remind").DailyAt("07:20").WithoutOverlapping()
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/assets", index)
			route.Get("/assets/create", create)
			route.Get("/assets/imports/create", createImport)
			route.Post("/assets/imports", storeImport)
			route.Post("/assets", store)
			route.Get("/assets/{asset}", show)
			route.Get("/assets/{asset}/edit", edit)
			route.Put("/assets/{asset}", update)
			route.Delete("/assets/{asset}", destroy)
			route.Post("/assets/sites", storeSite)
			route.Put("/assets/sites/{site}", updateSite)
			route.Delete("/assets/sites/{site}", destroySite)
			route.Get("/clients/{client}/assets", clientTab)

			route.Get("/portal/assets", portalIndex)
		})
	})

	return nil
}

func (*Assets) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "assets",
		Name:        "Assets",
		Version:     "0.1.0",
		Description: "Client sites and equipment: serials, who uses what, warranties, and spreadsheet import.",
	}
}

func (*Assets) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See client sites and assets", Resource: assetResource.Type},
		{Key: ManagePermission, Label: "Add, change, import, and remove client sites and assets", Resource: assetResource.Type},
	}
}

func (*Assets) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalAssets, Label: "See their equipment", Resource: assetResource.Type}}
}

func (*Assets) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Assets", Href: "/assets", Group: core.NavServices, Icon: "hard-drive", Order: 47, Permission: ViewPermission}}
}

func (*Assets) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Equipment", Href: "/portal/assets", Icon: "hard-drive", Order: 29, Permission: portalAssets, Check: portalHasAssets}}
}

func (*Assets) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Assets", Path: "/clients/{client}/assets", Group: core.ClientServices, Order: 29, Permission: ViewPermission, Summary: assetSummary, Optional: true}}
}

func (*Assets) QuickActions() []core.QuickAction {
	return []core.QuickAction{
		{Key: "assets.create", Label: "New asset", Href: "/assets/create", Icon: "hard-drive", Permission: ManagePermission},
		{Key: "assets.import", Label: "Import assets", Href: "/assets/imports/create", Icon: "hard-drive", Permission: ManagePermission},
	}
}

func (*Assets) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 39, Permission: ViewPermission, Load: loadDashboard}}
}

func (*Assets) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Assets) Signals() []signals.Kind {
	return []signals.Kind{{Key: "assets.warranty_ending", Label: "A client asset's warranty nears its end", Path: "/assets/{asset_id}", Permission: ViewPermission, Quiet: true}}
}

func (*Assets) Tools() []tools.Tool {
	return allTools()
}

func (*Assets) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "assets.assets",
		Title: "Assets",
		Body:  "Your clients' equipment and the sites it lives at: what it is, its serial, who uses it, and when its warranty ends. Import a spreadsheet to get started; Tradehall reminds you before warranties end.",
		Try:   "Import a client's equipment list.",
		Href:  "/assets",
	}}
}

func (*Assets) PortalTour() []core.TourStep {
	return []core.TourStep{{
		Key:   "assets.assets",
		Title: "Equipment",
		Body:  "The equipment we look after for you, where it is, who uses it, and when each warranty ends.",
		Href:  "/portal/assets",
	}}
}

// portalHasAssets shows the portal entry only to contacts whose client has equipment to show.
func portalHasAssets(ctx context.Context, user *models.User) (bool, int, error) {
	visible, err := visibleAssets(ctx, user, portalAssets)
	if err != nil {
		return false, 0, err
	}
	exists, err := model.Query[Asset]().Scope(visible).WhereEq("portal_visible", true).WhereNe("status", string(Retired)).Exists(ctx)

	return exists, 0, err
}
