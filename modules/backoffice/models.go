package backoffice

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Account is a vendor the business itself has an account with, such as its host, registrar, or
// phone provider. It holds where to sign in and how the account is secured, never the password.
type Account struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	URL        *string `json:"url" db:"url"`
	LoginEmail *string `json:"login_email"`
	// TwoFactor says where the account's second factor lives, such as "1Password" or "YubiKey".
	TwoFactor *string `json:"two_factor"`
	// PaidWith says how the account is paid, such as "Business card ending 4242".
	PaidWith  *string   `json:"paid_with"`
	Notes     *string   `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Costs []Cost `json:"costs,omitzero" model:"has_many"`
}

func (Account) TableName() string { return "backoffice_accounts" }

// Cadence is how often a cost is charged.
type Cadence string

const (
	Monthly Cadence = "monthly"
	Yearly  Cadence = "yearly"
	OneTime Cadence = "one_time"
)

var cadences = []string{string(Monthly), string(Yearly), string(OneTime)}

// Status is where a cost stands in the budget. Deferred and Cut costs stay for the record but
// leave the run rate and forecast.
type Status string

const (
	Running  Status = "running"
	Proposed Status = "proposed"
	Planned  Status = "planned"
	Deferred Status = "deferred"
	Cut      Status = "cut"
)

var statuses = []string{string(Running), string(Proposed), string(Planned), string(Deferred), string(Cut)}

// Counted says whether a cost in this status belongs in the forecast.
func (s Status) Counted() bool {
	return s == Running || s == Proposed || s == Planned
}

// Kind says who a cost is for: the business's own overhead, or a client's, passed through.
type Kind string

const (
	Overhead    Kind = "overhead"
	PassThrough Kind = "pass_through"
)

var costKinds = []string{string(Overhead), string(PassThrough)}

var categories = []string{
	"hosting", "software", "domains", "email", "phone", "ai", "hardware", "insurance", "legal", "fees", "marketing", "office", "other",
}

// Cost is one thing the business pays for: a server, a subscription, a renewal, a one-time buy.
type Cost struct {
	ID        int64           `json:"id"`
	AccountID *int64          `json:"account_id"`
	Name      string          `json:"name"`
	Category  string          `json:"category" db:",default"`
	Amount    numeric.Decimal `json:"amount"`
	Cadence   Cadence         `json:"cadence" db:",default"`
	Status    Status          `json:"status" db:",default"`
	Kind      Kind            `json:"kind" db:",default"`
	// ClientID is the client a pass-through cost is for.
	ClientID *int64     `json:"client_id"`
	StartsOn *date.Date `json:"starts_on"`
	// NextChargeOn is when it's next charged: the renewal date for a yearly cost, the billing day for
	// a monthly one, and the date of a one-time cost.
	NextChargeOn *date.Date `json:"next_charge_on"`
	Notes        *string    `json:"notes"`
	// Reminder is the smallest reminder threshold, in days, already sent for NextChargeOn.
	Reminder  *int      `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Account *Account       `json:"account,omitzero" model:"belongs_to"`
	Client  *models.Client `json:"client,omitzero" model:"belongs_to"`
}

func (Cost) TableName() string { return "backoffice_costs" }

// MonthlyAmount is what the cost comes to in an average month: a yearly cost spread over twelve,
// and nothing for a one-time cost.
func (c Cost) MonthlyAmount() numeric.Decimal {
	switch c.Cadence {
	case Monthly:
		return c.Amount
	case Yearly:
		return c.Amount.Div(numeric.FromInt(12), 6)
	default:
		return numeric.FromInt(0)
	}
}

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "backoffice_accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("url").Length(500).Nullable()
		table.String("login_email").Nullable()
		table.String("two_factor").Nullable()
		table.String("paid_with").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "backoffice_costs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("account_id").Nullable().References("backoffice_accounts").NullOnDelete()
		table.String("name")
		table.String("category").Length(32).Default("other")
		table.Decimal("amount", 12, 2).Default(0)
		table.String("cadence").Length(16).Default(string(Monthly))
		table.String("status").Length(16).Default(string(Running))
		table.String("kind").Length(16).Default(string(Overhead))
		table.ForeignID("client_id").Nullable().Constrained().NullOnDelete()
		table.Date("starts_on").Nullable()
		table.Date("next_charge_on").Nullable()
		table.Text("notes").Nullable()
		table.Integer("reminder").Nullable()
		table.Timestamps()
		table.Index("status")
	})
}
