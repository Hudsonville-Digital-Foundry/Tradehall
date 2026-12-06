// Package support handles tickets with threaded replies and internal notes, for staff and the
// client portal.
package support

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/mail"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/schema"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/fields"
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
	inbound       InboundConfig
}

func New() *Support {
	return &Support{}
}

func (s *Support) Register(app *laravel.Registrar) error {
	env := app.Env()
	s.notifyAddress = env.String("SUPPORT_NOTIFY_ADDRESS", "")
	s.inbound = InboundConfig{
		Address:              strings.ToLower(strings.TrimSpace(env.String("SUPPORT_INBOUND_ADDRESS", ""))),
		Token:                env.String("SUPPORT_INBOUND_TOKEN", ""),
		RequireAuthenticated: env.Bool("SUPPORT_INBOUND_REQUIRE_AUTH", true),
		IMAP: IMAPConfig{
			Host:     env.String("SUPPORT_IMAP_HOST", ""),
			Port:     env.Int("SUPPORT_IMAP_PORT", 993),
			Username: env.String("SUPPORT_IMAP_USERNAME", ""),
			Password: env.String("SUPPORT_IMAP_PASSWORD", ""),
			Mailbox:  env.String("SUPPORT_IMAP_MAILBOX", "INBOX"),
			TLS:      env.Bool("SUPPORT_IMAP_TLS", true),
		},
	}
	if address := s.inbound.Address; address != "" {
		if _, err := mail.ParseAddress(address); err != nil || strings.Contains(address, "+") {
			return fmt.Errorf("support: SUPPORT_INBOUND_ADDRESS %q must be a plain address such as support@example.com", address)
		}
	}
	if s.inbound.IMAP.enabled() && s.inbound.Address == "" {
		return errors.New("support: SUPPORT_IMAP_HOST needs SUPPORT_INBOUND_ADDRESS, the address that mailbox receives")
	}
	app.Services(s)

	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("support", files)

	app.Migrations(
		db.Migration{Name: "2026_12_02_200000_create_support_tables", Run: createSupportTables},
		db.Migration{Name: "2026_12_06_100000_create_inbound_emails_table", Run: createInboundEmailsTable},
		db.Migration{Name: "2026_12_06_210000_create_ticket_attachments_table", Run: createTicketAttachmentsTable},
	)

	app.Commands(&fetchMailCommand{})
	if s.inbound.IMAP.enabled() {
		app.Schedule(func(ctx context.Context, s *schedule.Schedule) {
			s.Command("support:fetch-mail").EveryMinute().WithoutOverlapping()
		})
	}
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Post("/support/inbound-email", storeInbound)
	})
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
			route.Get("/tickets/create", create)
			route.Post("/tickets", store)
			route.Get("/tickets/{ticket}", show)
			route.Patch("/tickets/{ticket}", update)
			route.Post("/tickets/{ticket}/replies", storeReply)
			route.Get("/tickets/{ticket}/attachments/{attachment}", showAttachment)

			route.Get("/clients/{client}/tickets", clientIndex)
			route.Get("/support/inbound-email", inboundIndex)

			route.Get("/portal/tickets", portalIndex)
			route.Get("/portal/tickets/create", portalCreate)
			route.Post("/portal/tickets", portalStore)
			route.Get("/portal/tickets/{ticket}", portalShow)
			route.Post("/portal/tickets/{ticket}/replies", portalReply)
			route.Get("/portal/tickets/{ticket}/attachments/{attachment}", portalAttachment)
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
		{Key: manageTickets, Label: "Open, reply to, and update tickets"},
	}
}

func (*Support) QuickActions() []core.QuickAction {
	return []core.QuickAction{{Key: "tickets.create", Label: "New ticket", Href: "/tickets/create", Icon: "life-buoy", Permission: manageTickets}}
}

func (*Support) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Tickets", Href: "/tickets", Group: core.NavWork, Icon: "life-buoy", Order: 20, Permission: viewTickets}}
}

func (*Support) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Support", Href: "/portal/tickets", Icon: "life-buoy", Order: 10}}
}

func (*Support) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Tickets", Path: "/clients/{client}/tickets", Order: 10, Permission: viewTickets}}
}

func (*Support) CustomFields() []fields.Entity {
	return []fields.Entity{{
		Key: "ticket", Label: "Tickets", Module: "support", Table: "tickets",
		ViewPermission: viewTickets, EditPermission: manageTickets, Portal: true,
		Find: fields.FindModel(func(ticket Ticket) *int64 { return &ticket.ClientID }),
	}}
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
