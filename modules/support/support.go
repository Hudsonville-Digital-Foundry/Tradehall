// Package support handles tickets with threaded replies and internal notes, for staff and the
// client portal.
package support

import (
	"context"
	"embed"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/signals"
	"tradehall/core/tools"
)

const (
	viewTickets   = "support.tickets.view"
	manageTickets = "support.tickets.manage"
)

//go:embed resources/views
var views embed.FS

type Support struct {
	core.Defaults

	// notifyAddress is where client activity on unassigned tickets is emailed. Empty sends nothing.
	notifyAddress string
}

func New() *Support {
	return &Support{}
}

func (s *Support) Register(app *laravel.Registrar) error {
	s.notifyAddress = app.Env().String("SUPPORT_NOTIFY_ADDRESS", "")
	app.Services(s)

	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("support", files)

	app.Migrations(db.Migration{Name: "2026_12_02_200000_create_support_tables", Run: createSupportTables})
	app.Listeners(
		laravel.Listen(recordOpened),
		laravel.Listen(emailStaffOnOpen),
		laravel.Listen(signalOpened),
		laravel.Listen(recordReply),
		laravel.Listen(emailOtherSide),
		laravel.Listen(signalClientReply),
		laravel.Listen(publishOpened),
		laravel.Listen(publishReplied),
	)

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/tickets", index)
			route.Get("/tickets/{ticket}", show)
			route.Patch("/tickets/{ticket}", update)
			route.Post("/tickets/{ticket}/replies", storeReply)

			route.Get("/clients/{client}/tickets", clientIndex)

			route.Get("/portal/tickets", portalIndex)
			route.Get("/portal/tickets/create", portalCreate)
			route.Post("/portal/tickets", portalStore)
			route.Get("/portal/tickets/{ticket}", portalShow)
			route.Post("/portal/tickets/{ticket}/replies", portalReply)
		})
	})

	return nil
}

func (*Support) Manifest() core.Manifest {
	return core.Manifest{ID: "support", Name: "Support", Version: "0.1.0", Description: "Tickets, replies, and internal notes."}
}

func (*Support) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewTickets, Label: "View tickets"},
		{Key: manageTickets, Label: "Reply to and update tickets"},
	}
}

func (*Support) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Tickets", Href: "/tickets", Permission: viewTickets}}
}

func (*Support) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Support", Href: "/portal/tickets"}}
}

func (*Support) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Tickets", Path: "/clients/{client}/tickets", Permission: viewTickets}}
}

func (*Support) Tools() []tools.Tool {
	return allTools()
}

func (*Support) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 10, Permission: viewTickets, Load: loadDashboard}}
}

func (*Support) Signals() []signals.Kind {
	return []signals.Kind{
		{Key: "support.ticket_opened", Label: "A client opens a ticket"},
		{Key: "support.client_replied", Label: "A client replies to a ticket"},
	}
}

func createSupportTables(ctx context.Context) error {
	err := schema.Create(ctx, "tickets", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("assignee_id").Nullable().References("users").NullOnDelete()
		table.String("subject")
		table.String("status").Default("open")
		table.String("priority").Default("normal")
		table.Timestamp("last_reply_at").Nullable()
		table.Timestamps()

		table.Index("status", "last_reply_at")
		table.Index("client_id", "status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "ticket_replies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("ticket_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Text("body")
		table.Boolean("internal").Default(false)
		table.Timestamps()
	})
}
