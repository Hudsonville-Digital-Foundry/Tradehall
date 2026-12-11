// Package contracts holds agreements clients sign in the portal with a typed-name electronic
// signature, and the templates staff start them from.
package contracts

import (
	"embed"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/fields"
	"tradehall/core/signals"
	"tradehall/core/tools"
)

const (
	viewContracts   = "contracts.contracts.view"
	manageContracts = "contracts.contracts.manage"
	portalContracts = "contracts.portal.contracts"
)

//go:embed resources/views
var views embed.FS

type Contracts struct {
	core.Defaults
}

func New() *Contracts {
	return &Contracts{}
}

func (*Contracts) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("contracts", files)

	app.Migrations(
		db.Migration{Name: "2026_12_06_140000_create_contracts_tables", Run: createContractsTables},
	)
	app.Listeners(
		laravel.Listen(emailSent),
		laravel.Listen(emailSigned),
		laravel.Listen(recordSent),
		laravel.Listen(recordSigned),
		laravel.Listen(recordDeclined),
		laravel.Listen(publishSent),
		laravel.Listen(publishSigned),
		laravel.Listen(publishDeclined),
		laravel.Listen(signalSigned),
		laravel.Listen(signalDeclined),
	)

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/contracts", index)
			route.Get("/clients/{client}/contracts", clientIndex)
			route.Get("/contracts/create", create)
			route.Post("/contracts", store)
			route.Get("/contracts/{contract}", show)
			route.Get("/contracts/{contract}/edit", edit)
			route.Put("/contracts/{contract}", update)
			route.Delete("/contracts/{contract}", destroy)
			route.Post("/contracts/{contract}/send", send)
			route.Post("/contracts/{contract}/withdraw", withdraw)
			route.Get("/contracts/{contract}/print", printable)

			route.Get("/contract-templates", templateIndex)
			route.Get("/contract-templates/create", templateCreate)
			route.Post("/contract-templates", templateStore)
			route.Get("/contract-templates/{template}/edit", templateEdit)
			route.Put("/contract-templates/{template}", templateUpdate)
			route.Delete("/contract-templates/{template}", templateDestroy)

			route.Get("/portal/contracts", portalIndex)
			route.Get("/portal/contracts/{contract}", portalShow)
			route.Post("/portal/contracts/{contract}/sign", portalSign)
			route.Post("/portal/contracts/{contract}/decline", portalDecline)
		})
	})

	return nil
}

func (*Contracts) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "contracts",
		Name:        "Contracts",
		Version:     "0.1.0",
		Description: "Contracts clients sign online, with a printable signing record, and reusable templates.",
	}
}

func (*Contracts) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewContracts, Label: "View contracts", Resource: contractResource.Type},
		{Key: manageContracts, Label: "Write and send contracts and templates", Resource: contractResource.Type},
	}
}

func (*Contracts) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "contracts.create", Label: "New contract", Href: "/contracts/create", Icon: "signature", Permission: manageContracts}}
}

func (*Contracts) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Contracts", Path: "/clients/{client}/contracts", Group: core.ClientBilling, Order: 50, Permission: viewContracts, Summary: contractSummary, Optional: true}}
}

func (*Contracts) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Contracts", Href: "/contracts", Group: core.NavSales, Icon: "signature", Order: 30, Permission: viewContracts}}
}

func (*Contracts) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalContracts, Label: "See and sign contracts", Resource: contractResource.Type}}
}

func (*Contracts) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Contracts", Href: "/portal/contracts", Permission: portalContracts, Icon: "signature", Order: 50}}
}

func (*Contracts) Signals() []signals.Kind {
	return []signals.Kind{
		{Key: "contracts.contract_signed", Label: "A client signs a contract", Path: "/contracts/{contract_id}", Permission: viewContracts},
		{Key: "contracts.contract_declined", Label: "A client declines a contract", Path: "/contracts/{contract_id}", Permission: viewContracts},
	}
}

func (*Contracts) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Contracts) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 22, Permission: viewContracts, Load: loadDashboard}}
}

func (*Contracts) CustomFields() []fields.Entity {
	return []fields.Entity{{
		Key: "contract", Label: "Contracts", Module: "contracts", Table: "contracts",
		ViewPermission: viewContracts, EditPermission: manageContracts, Portal: true,
		Find: fields.FindModel(func(contract Contract) *int64 { return &contract.ClientID }),
	}}
}

func (*Contracts) Tools() []tools.Tool {
	return allTools()
}
