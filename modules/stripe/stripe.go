// Package stripe lets clients pay invoices on Stripe's hosted Checkout page, keep cards on file,
// manage them in Stripe's hosted customer portal, and turn on autopay so new invoices charge their
// saved card. No card data touches Tradehall.
package stripe

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
	"go.laravel.com/routing"
	"go.laravel.com/schema"

	"tradehall/core"
)

type Config struct {
	// SecretKey is the secret API key. Empty turns online payment off.
	SecretKey string
	// WebhookSecret is the signing secret of the webhook endpoint pointed at /stripe/webhook.
	WebhookSecret string
	Currency      string
}

type Stripe struct {
	core.Defaults

	config Config
}

func New() *Stripe {
	return &Stripe{}
}

func settings(ctx context.Context) Config {
	return laravel.ServicesOf[*Stripe](ctx).config
}

func (s *Stripe) Register(app *laravel.Registrar) error {
	env := app.Env()
	s.config = Config{
		SecretKey:     env.String("STRIPE_SECRET", ""),
		WebhookSecret: env.String("STRIPE_WEBHOOK_SECRET", ""),
		Currency:      env.String("STRIPE_CURRENCY", "usd"),
	}
	app.Services(s)

	app.Migrations(db.Migration{Name: "2026_12_03_500000_create_stripe_tables", Run: createStripeTables})
	app.Listeners(laravel.Listen(queueAutopay))
	app.Jobs(ChargeInvoice{})

	// Stripe signs its webhook instead of sending a CSRF token or a session.
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Post("/stripe/webhook", storeWebhook)
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Post("/portal/invoices/{invoice}/checkout", storeCheckout)
			route.Get("/portal/invoices/{invoice}/checkout", showCheckout)
			route.Get("/portal/billing", showBilling)
			route.Post("/portal/billing/cards", manageCards)
			route.Put("/portal/billing/autopay", updateAutopay)
		})
	})

	return nil
}

// configured reports whether a secret key is set. Without one the module hides its buttons and
// pages.
func (s *Stripe) configured() bool {
	return s.config.SecretKey != ""
}

func (*Stripe) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "stripe",
		Name:        "Stripe",
		Version:     "0.1.0",
		Description: "Online card payments, saved cards, and autopay through Stripe's hosted pages.",
	}
}

func (s *Stripe) PortalNavigation() []core.NavItem {
	if !s.configured() {
		return nil
	}

	return []core.NavItem{{Label: "Billing", Href: "/portal/billing"}}
}

func (s *Stripe) InvoiceActions() []core.InvoiceAction {
	if !s.configured() {
		return nil
	}

	return []core.InvoiceAction{{Label: "Pay online", Path: "/portal/invoices/{invoice}/checkout"}}
}

// Customer is the Stripe customer that holds a client's saved cards.
type Customer struct {
	ID               int64      `json:"id"`
	ClientID         int64      `json:"client_id"`
	CustomerID       string     `json:"customer_id"`
	Autopay          bool       `json:"autopay" db:",default"`
	AutopayEnabledAt *time.Time `json:"autopay_enabled_at"`
	AutopayEnabledBy *int64     `json:"autopay_enabled_by"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (Customer) TableName() string { return "stripe_customers" }

type PaymentKind string

const (
	// Checkout is a payment the client made on Stripe's hosted Checkout page.
	Checkout PaymentKind = "checkout"
	// Autopay is a charge Tradehall made to the client's saved card.
	Autopay PaymentKind = "autopay"
)

type PaymentStatus string

const (
	Pending   PaymentStatus = "pending"
	Succeeded PaymentStatus = "succeeded"
	Failed    PaymentStatus = "failed"
)

// Payment is one attempt to collect an invoice through Stripe: a Checkout Session or a
// PaymentIntent.
type Payment struct {
	ID             int64           `json:"id"`
	InvoiceID      int64           `json:"invoice_id"`
	Kind           PaymentKind     `json:"kind"`
	StripeID       string          `json:"stripe_id"`
	Amount         numeric.Decimal `json:"amount"`
	Status         PaymentStatus   `json:"status" db:",default"`
	FailureMessage *string         `json:"failure_message"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (Payment) TableName() string { return "stripe_payments" }

func createStripeTables(ctx context.Context) error {
	err := schema.Create(ctx, "stripe_customers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Unique().Constrained().CascadeOnDelete()
		table.String("customer_id").Unique()
		table.Boolean("autopay").Default(false)
		table.Timestamp("autopay_enabled_at").Nullable()
		table.ForeignID("autopay_enabled_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "stripe_payments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("invoice_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("stripe_id").Unique()
		table.Decimal("amount", 12, 2)
		table.String("status").Default("pending")
		table.String("failure_message").Nullable()
		table.Timestamps()

		table.Index("invoice_id", "status")
	})
}
