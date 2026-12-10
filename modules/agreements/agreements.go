// Package agreements holds the monthly plans a business sells and the clients on them: priced
// flat, per user, or per device, with included support hours and add-ons, billed once a month
// through invoicing with the month's support time and a credit for the hours the plan includes.
package agreements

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
	"tradehall/core/tools"
)

const (
	viewAgreements   = "agreements.agreements.view"
	manageAgreements = "agreements.agreements.manage"
	portalPlan       = "agreements.portal.plan"
)

// ManagePermission lets a person start, change, and end agreements. Other modules check it before
// changing an agreement through SetSeats.
const ManagePermission = manageAgreements

type Agreements struct {
	core.Defaults
}

func New() *Agreements {
	return &Agreements{}
}

func (*Agreements) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_08_300000_create_agreements_tables", Run: createAgreementsTables})
	app.Commands(&billCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		// After invoicing:recur at 06:00, so a client's own recurring invoice and their agreement don't race.
		s.Command("agreements:bill").Cron("30 6 * * *").WithoutOverlapping()
	})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/agreements", index)
			route.Get("/agreements/create", create)
			route.Post("/agreements", store)
			route.Get("/agreements/{agreement}", show)
			route.Get("/agreements/{agreement}/edit", edit)
			route.Put("/agreements/{agreement}", update)
			route.Post("/agreements/{agreement}/ending", storeEnding)
			route.Get("/clients/{client}/agreements", clientTab)

			route.Get("/settings/agreements", plansIndex)
			route.Post("/settings/agreements/plans", storePlan)
			route.Put("/settings/agreements/plans/{plan}", updatePlan)

			route.Get("/portal/plan", portalShow)
		})
	})

	return nil
}

func (*Agreements) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "agreements",
		Name:        "Agreements",
		Version:     "0.1.0",
		Description: "Monthly plans priced flat, per user, or per device, with included hours, billed through invoicing.",
	}
}

func (*Agreements) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewAgreements, Label: "View agreements and plans", Resource: agreementResource.Type},
		{Key: manageAgreements, Label: "Start, change, and end agreements, and edit plans", Resource: agreementResource.Type},
	}
}

func (*Agreements) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalPlan, Label: "See their plan, its price, and this month's hours", Resource: agreementResource.Type}}
}

func (*Agreements) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Agreements", Href: "/agreements", Group: core.NavSales, Icon: "file-check", Order: 35, Permission: viewAgreements}}
}

func (*Agreements) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Your plan", Href: "/portal/plan", Icon: "file-check", Order: 55, Permission: portalPlan, Check: portalHasAgreement}}
}

func (*Agreements) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Agreement", Path: "/clients/{client}/agreements", Group: core.ClientBilling, Order: 45, Permission: viewAgreements, Summary: agreementSummary, Optional: true}}
}

func (*Agreements) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Agreement plans",
		Href:        "/settings/agreements",
		Description: "The monthly plans you sell, to start client agreements from.",
		Group:       core.Services,
		Permission:  manageAgreements,
		Keywords:    []string{"plans", "managed services", "monthly", "recurring"},
	}}
}

func (*Agreements) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "agreements.create", Label: "New agreement", Href: "/agreements/create", Icon: "file-check", Permission: manageAgreements}}
}

func (*Agreements) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Agreements) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 22, Permission: viewAgreements, Load: loadDashboard}}
}

func (*Agreements) Tools() []tools.Tool {
	return allTools()
}

func (*Agreements) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "agreements.agreements",
		Title: "Agreements",
		Body:  "Each client's monthly plan: the price, how many users or devices it covers, and the support hours it includes. Every month it bills on one invoice with the hours you logged, less the hours the plan covers.",
		Try:   "Add a plan under Settings, then start an agreement from it.",
		Href:  "/agreements",
	}}
}

// portalHasAgreement shows Your plan only to contacts whose client has an agreement.
func portalHasAgreement(ctx context.Context, user *models.User) (bool, int, error) {
	visible, err := visibleAgreements(ctx, user, portalPlan)
	if err != nil {
		return false, 0, err
	}
	exists, err := model.Query[Agreement]().Scope(visible).Exists(ctx)

	return exists, 0, err
}
