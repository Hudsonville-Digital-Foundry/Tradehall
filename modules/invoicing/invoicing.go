// Package invoicing handles invoices, line items, payments, and turning other modules' billable
// work into invoices.
package invoicing

import (
	"context"
	"embed"
	"io/fs"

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
	"tradehall/core/tools"
)

const (
	viewInvoices   = "invoicing.invoices.view"
	manageInvoices = "invoicing.invoices.manage"
)

//go:embed resources/views
var views embed.FS

type Invoicing struct {
	core.Defaults
}

func New() *Invoicing {
	return &Invoicing{}
}

func (*Invoicing) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("invoicing", files)

	app.Migrations(
		db.Migration{Name: "2026_12_02_100000_create_invoicing_tables", Run: createInvoicingTables},
		db.Migration{Name: "2026_12_03_100000_create_recurring_invoices_tables", Run: createRecurringInvoicesTables},
		db.Migration{Name: "2026_12_06_100000_add_invoice_documents", Run: addInvoiceDocuments},
		db.Migration{Name: "2026_12_06_110000_add_invoice_voiding", Run: addInvoiceVoiding},
		db.Migration{Name: "2026_12_06_120000_create_quotes_tables", Run: createQuotesTables},
		db.Migration{Name: "2026_12_06_130000_add_quote_answer_url", Run: addQuoteAnswerURL},
	)
	app.Listeners(
		laravel.Listen(recordIssued),
		laravel.Listen(emailIssued),
		laravel.Listen(recordPaid),
		laravel.Listen(emailReceipt),
		laravel.Listen(recordVoided),
		laravel.Listen(emailQuote),
		laravel.Listen(recordQuoteSent),
		laravel.Listen(recordQuoteAccepted),
		laravel.Listen(recordQuoteDeclined),
		laravel.Listen(publishIssued),
		laravel.Listen(publishPaid),
		laravel.Listen(publishVoided),
		laravel.Listen(publishQuoteSent),
		laravel.Listen(publishQuoteAccepted),
		laravel.Listen(publishQuoteDeclined),
	)
	app.Commands(&recurCommand{})
	app.Schedule(func(ctx context.Context, s *schedule.Schedule) {
		s.Command("invoicing:recur").DailyAt("06:00").WithoutOverlapping()
	})

	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/invoices", index)
			route.Get("/invoices/create", create)
			route.Post("/invoices", store)
			route.Get("/invoices/{invoice}", show)
			route.Get("/invoices/{invoice}/print", printable)
			route.Post("/invoices/{invoice}/payment", storePayment)
			route.Post("/invoices/{invoice}/void", storeVoid)

			route.Get("/clients/{client}/invoices", clientIndex)
			route.Post("/clients/{client}/invoices", clientStore)
			route.Get("/clients/{client}/recurring/create", createRecurring)
			route.Post("/clients/{client}/recurring", storeRecurring)
			route.Delete("/recurring/{recurring_invoice}", destroyRecurring)

			route.Get("/quotes", quoteIndex)
			route.Get("/quotes/create", quoteCreate)
			route.Post("/quotes", quoteStore)
			route.Get("/quotes/{quote}", quoteShow)
			route.Get("/quotes/{quote}/print", quotePrintable)
			route.Post("/quotes/{quote}/withdraw", quoteWithdraw)

			route.Get("/portal/quotes", portalQuoteIndex)
			route.Get("/portal/quotes/{quote}", portalQuoteShow)
			route.Post("/portal/quotes/{quote}/accept", portalQuoteAccept)
			route.Post("/portal/quotes/{quote}/decline", portalQuoteDecline)

			route.Get("/portal/invoices", portalIndex)
			route.Get("/portal/invoices/{invoice}", portalShow)
		})
	})

	return nil
}

func (*Invoicing) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "invoicing",
		Name:        "Invoicing",
		Version:     "0.1.0",
		Description: "Quotes, invoices, payments, and billing for other modules' work.",
	}
}

func (*Invoicing) Permissions() []core.Permission {
	return []core.Permission{
		{Key: viewInvoices, Label: "View invoices"},
		{Key: manageInvoices, Label: "Create invoices and record payments"},
	}
}

func (*Invoicing) QuickActions() []core.QuickAction {
	return []core.QuickAction{
		{Key: "invoices.create", Label: "New invoice", Href: "/invoices/create", Icon: "receipt", Permission: manageInvoices},
		{Key: "quotes.create", Label: "New quote", Href: "/quotes/create", Icon: "file-text", Permission: manageInvoices},
	}
}

func (*Invoicing) Navigation() []core.NavItem {
	return []core.NavItem{
		{Label: "Invoices", Href: "/invoices", Group: core.NavSales, Icon: "receipt", Order: 40, Permission: viewInvoices},
		{Label: "Quotes", Href: "/quotes", Group: core.NavSales, Icon: "file-text", Order: 20, Permission: viewInvoices},
	}
}

func (*Invoicing) PortalNavigation() []core.NavItem {
	return []core.NavItem{
		{Label: "Quotes", Href: "/portal/quotes", Icon: "file-text", Order: 40},
		{Label: "Invoices", Href: "/portal/invoices", Icon: "receipt", Order: 60},
	}
}

func (*Invoicing) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Invoices", Path: "/clients/{client}/invoices", Permission: viewInvoices}}
}

func (*Invoicing) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 20, Permission: viewInvoices, Load: loadDashboard}}
}

func (*Invoicing) Tools() []tools.Tool {
	return allTools()
}

func createInvoicingTables(ctx context.Context) error {
	err := schema.Create(ctx, "invoices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("number").Unique()
		table.String("status").Default("open")
		table.Date("issued_on")
		table.Date("due_on")
		table.Text("notes").Nullable()
		table.Decimal("total", 12, 2).Default(0)
		table.Timestamp("paid_at").Nullable()
		table.Timestamps()

		table.Index("client_id", "status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "invoice_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("invoice_id").Constrained().CascadeOnDelete()
		table.String("description")
		table.Decimal("quantity", 10, 2)
		table.Decimal("unit_price", 12, 2)
		table.Decimal("amount", 12, 2)
		table.ForeignID("billable_item_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()
	})
}

func createRecurringInvoicesTables(ctx context.Context) error {
	err := schema.Create(ctx, "recurring_invoices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("interval")
		table.Date("starts_on")
		table.Integer("issued_count").Default(0)
		table.Date("next_on")
		table.Date("ends_on").Nullable()
		table.Integer("due_days").Default(30)
		table.Text("notes").Nullable()
		table.Boolean("active").Default(true)
		table.Timestamps()

		table.Index("active", "next_on")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "recurring_invoice_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("recurring_invoice_id").Constrained().CascadeOnDelete()
		table.String("description")
		table.Decimal("quantity", 10, 2)
		table.Decimal("unit_price", 12, 2)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "invoices", func(table *schema.Blueprint) {
		table.ForeignID("recurring_invoice_id").Nullable().Constrained().NullOnDelete()
	})
}

// addInvoiceDocuments stores what a payment provider produced for an invoice: its PDF and the tax
// it calculated.
func addInvoiceDocuments(ctx context.Context) error {
	return schema.Alter(ctx, "invoices", func(table *schema.Blueprint) {
		table.Decimal("tax", 12, 2).Default(0)
		table.Text("pdf_url").Nullable()
	})
}

func addInvoiceVoiding(ctx context.Context) error {
	return schema.Alter(ctx, "invoices", func(table *schema.Blueprint) {
		table.Timestamp("voided_at").Nullable()
		table.String("void_reason").Nullable()
	})
}

func (*Invoicing) CustomFields() []fields.Entity {
	return []fields.Entity{
		{
			Key: "invoice", Label: "Invoices", Module: "invoicing", Table: "invoices",
			ViewPermission: viewInvoices, EditPermission: manageInvoices, Portal: true,
			Find: fields.FindModel(func(invoice Invoice) *int64 { return &invoice.ClientID }),
		},
		{
			Key: "quote", Label: "Quotes", Module: "invoicing", Table: "quotes",
			ViewPermission: viewInvoices, EditPermission: manageInvoices, Portal: true,
			Find: fields.FindModel(func(quote Quote) *int64 { return &quote.ClientID }),
		},
	}
}
