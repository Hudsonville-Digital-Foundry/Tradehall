package agreements

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Pricing is how a plan's price grows with the client.
type Pricing string

const (
	Flat      Pricing = "flat"
	PerUser   Pricing = "per_user"
	PerDevice Pricing = "per_device"
)

var pricings = []Pricing{Flat, PerUser, PerDevice}

func pricingValues() []string {
	values := make([]string, len(pricings))
	for i, p := range pricings {
		values[i] = string(p)
	}

	return values
}

// Unit names what a plan counts, such as "user", or "" for a flat price.
func (p Pricing) Unit() string {
	switch p {
	case PerUser:
		return "user"
	case PerDevice:
		return "device"
	default:
		return ""
	}
}

// Plan is something you sell, such as "Essentials, $65 a user with 1 hour included". An
// agreement copies a plan's terms, so changing a plan never changes a signed agreement.
type Plan struct {
	ID            int64           `json:"id"`
	Name          string          `json:"name"`
	Description   *string         `json:"description"`
	Pricing       Pricing         `json:"pricing"`
	Price         numeric.Decimal `json:"price"`
	IncludedHours numeric.Decimal `json:"included_hours"`
	Active        bool            `json:"active" db:",default"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (Plan) TableName() string { return "agreement_plans" }

// Agreement is a client's monthly plan: its price, how many users or devices it covers, the
// support hours it includes, and any add-ons.
type Agreement struct {
	ID            int64           `json:"id"`
	ClientID      int64           `json:"client_id"`
	PlanID        *int64          `json:"plan_id"`
	Name          string          `json:"name"`
	Pricing       Pricing         `json:"pricing"`
	Price         numeric.Decimal `json:"price"`
	Quantity      int             `json:"quantity" db:",default"`
	IncludedHours numeric.Decimal `json:"included_hours"`
	StartsOn      date.Date       `json:"starts_on"`
	EndsOn        *date.Date      `json:"ends_on"`
	BilledCount   int             `json:"billed_count" db:",default"`
	NextBillOn    *date.Date      `json:"next_bill_on"`
	Notes         *string         `json:"notes"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`

	Client *models.Client  `json:"client,omitzero" model:"belongs_to"`
	Lines  []AgreementLine `json:"lines,omitzero" model:"has_many"`
}

// AgreementLine is a fixed monthly add-on, such as backup storage or a software license.
type AgreementLine struct {
	ID          int64           `json:"id"`
	AgreementID int64           `json:"agreement_id"`
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (l AgreementLine) Amount() numeric.Decimal {
	return l.Quantity.Mul(l.UnitPrice)
}

// Bill is one month an agreement billed: the plan, its add-ons, and the support hours it covered.
type Bill struct {
	ID            int64           `json:"id"`
	AgreementID   int64           `json:"agreement_id"`
	PeriodStart   date.Date       `json:"period_start"`
	PeriodEnd     date.Date       `json:"period_end"`
	Amount        numeric.Decimal `json:"amount"`
	HoursUsed     numeric.Decimal `json:"hours_used"`
	HoursCovered  numeric.Decimal `json:"hours_covered"`
	Credit        numeric.Decimal `json:"credit"`
	InvoiceID     *int64          `json:"invoice_id"`
	InvoiceNumber *string         `json:"invoice_number"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (Bill) TableName() string { return "agreement_bills" }

// Units is how many users or devices the price is multiplied by: 1 for a flat price.
func (a Agreement) Units() int {
	if a.Pricing == Flat {
		return 1
	}

	return a.Quantity
}

// PlanAmount is the plan's part of each month's bill, before add-ons.
func (a Agreement) PlanAmount() numeric.Decimal {
	return a.Price.Mul(numeric.FromInt(int64(a.Units()))).Round(2)
}

// MonthlyAmount is what the agreement bills each month before covered hours: the plan and its add-ons.
func (a Agreement) MonthlyAmount() numeric.Decimal {
	total := a.PlanAmount()
	for _, line := range a.Lines {
		total = total.Add(line.Amount())
	}

	return total.Round(2)
}

// IsActive reports whether the agreement still bills: it has started and not ended.
func (a Agreement) IsActive(today date.Date) bool {
	return !a.StartsOn.After(today) && (a.EndsOn == nil || !a.EndsOn.Before(today))
}

// Status is upcoming, active, or ended.
func (a Agreement) Status(today date.Date) string {
	switch {
	case a.EndsOn != nil && a.EndsOn.Before(today):
		return "ended"
	case a.StartsOn.After(today):
		return "upcoming"
	default:
		return "active"
	}
}

// period is the month that bill number n (counting from 0) covers. Counting from the start date
// keeps an agreement that starts on the 31st on the 31st after February.
func (a Agreement) period(n int) (date.Date, date.Date) {
	return a.StartsOn.AddMonths(n), a.StartsOn.AddMonths(n + 1).AddDays(-1)
}

func createAgreementsTables(ctx context.Context) error {
	err := schema.Create(ctx, "agreement_plans", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("description").Nullable()
		table.String("pricing")
		table.Decimal("price", 12, 2)
		table.Decimal("included_hours", 6, 2).Default(0)
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "agreements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("plan_id").Nullable().References("agreement_plans").NullOnDelete()
		table.String("name")
		table.String("pricing")
		table.Decimal("price", 12, 2)
		table.Integer("quantity").Default(1)
		table.Decimal("included_hours", 6, 2).Default(0)
		table.Date("starts_on")
		table.Date("ends_on").Nullable()
		table.Integer("billed_count").Default(0)
		table.Date("next_bill_on").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("next_bill_on")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "agreement_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agreement_id").Constrained().CascadeOnDelete()
		table.String("description")
		table.Decimal("quantity", 10, 2)
		table.Decimal("unit_price", 12, 2)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "agreement_bills", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agreement_id").Constrained().CascadeOnDelete()
		table.Date("period_start")
		table.Date("period_end")
		table.Decimal("amount", 12, 2)
		table.Decimal("hours_used", 8, 2).Default(0)
		table.Decimal("hours_covered", 8, 2).Default(0)
		table.Decimal("credit", 12, 2).Default(0)
		table.ForeignID("invoice_id").Nullable().Constrained().NullOnDelete()
		table.String("invoice_number").Nullable()
		table.Timestamps()

		table.Unique("agreement_id", "period_start")
	})
}
