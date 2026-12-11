// Package proposals pitches work to clients: a written scope with optional pricing and an
// optional contract, which the client accepts and signs in one step in the portal.
package proposals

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
	viewProposals   = "proposals.proposals.view"
	manageProposals = "proposals.proposals.manage"
	portalProposals = "proposals.portal.proposals"
)

//go:embed resources/views
var views embed.FS

type Proposals struct {
	core.Defaults
}

func New() *Proposals {
	return &Proposals{}
}

func (*Proposals) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("proposals", files)

	app.Migrations(
		db.Migration{Name: "2026_12_06_150000_create_proposals_tables", Run: createProposalsTables},
	)
	app.Listeners(
		laravel.Listen(emailSent),
		laravel.Listen(recordSent),
		laravel.Listen(recordAccepted),
		laravel.Listen(recordDeclined),
		laravel.Listen(publishSent),
		laravel.Listen(publishAccepted),
		laravel.Listen(publishDeclined),
		laravel.Listen(signalAccepted),
		laravel.Listen(signalDeclined),
	)

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/proposals", index)
			route.Get("/clients/{client}/proposals", clientIndex)
			route.Get("/proposals/create", create)
			route.Post("/proposals", store)
			route.Get("/proposals/{proposal}", show)
			route.Get("/proposals/{proposal}/edit", edit)
			route.Put("/proposals/{proposal}", update)
			route.Delete("/proposals/{proposal}", destroy)
			route.Post("/proposals/{proposal}/send", send)
			route.Post("/proposals/{proposal}/withdraw", withdraw)

			route.Get("/portal/proposals", portalIndex)
			route.Get("/portal/proposals/{proposal}", portalShow)
			route.Post("/portal/proposals/{proposal}/accept", portalAccept)
			route.Post("/portal/proposals/{proposal}/decline", portalDecline)
		})
	})

	return nil
}

func (*Proposals) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "proposals",
		Name:        "Proposals",
		Version:     "0.1.0",
		Description: "Proposals with a scope, pricing, and contract that clients accept and sign in one step.",
	}
}

func (*Proposals) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewProposals, Label: "View proposals", Resource: proposalResource.Type},
		{Key: manageProposals, Label: "Write and send proposals", Resource: proposalResource.Type},
	}
}

func (*Proposals) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "proposals.create", Label: "New proposal", Href: "/proposals/create", Icon: "presentation", Permission: manageProposals}}
}

func (*Proposals) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Proposals", Path: "/clients/{client}/proposals", Group: core.ClientBilling, Order: 30, Permission: viewProposals, Summary: proposalSummary, Optional: true}}
}

func (*Proposals) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Proposals", Href: "/proposals", Group: core.NavSales, Icon: "presentation", Order: 10, Permission: viewProposals}}
}

func (*Proposals) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalProposals, Label: "See proposals and accept or decline them", Resource: proposalResource.Type}}
}

func (*Proposals) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Proposals", Href: "/portal/proposals", Permission: portalProposals, Icon: "presentation", Order: 30}}
}

func (*Proposals) Signals() []signals.Kind {
	return []signals.Kind{
		{Key: "proposals.proposal_accepted", Label: "A client accepts a proposal", Path: "/proposals/{proposal_id}", Permission: viewProposals},
		{Key: "proposals.proposal_declined", Label: "A client declines a proposal", Path: "/proposals/{proposal_id}", Permission: viewProposals},
	}
}

func (*Proposals) Events() []catalog.Kind {
	return catalogKinds()
}

func (*Proposals) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 21, Permission: viewProposals, Load: loadDashboard}}
}

func (*Proposals) CustomFields() []fields.Entity {
	return []fields.Entity{{
		Key: "proposal", Label: "Proposals", Module: "proposals", Table: "proposals",
		ViewPermission: viewProposals, EditPermission: manageProposals, Portal: true,
		Find: fields.FindModel(func(proposal Proposal) *int64 { return &proposal.ClientID }),
	}}
}

func (*Proposals) Tools() []tools.Tool {
	return allTools()
}
