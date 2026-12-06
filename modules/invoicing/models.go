package invoicing

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"tradehall/core/models"
)

type Status string

const (
	Open Status = "open"
	Paid Status = "paid"
	// Void is an invoice withdrawn before it was paid, such as one issued by mistake. It stays on
	// record with its number, and its billable work goes back to unbilled.
	Void Status = "void"
)

type Invoice struct {
	ID                 int64           `json:"id"`
	ClientID           int64           `json:"client_id"`
	Number             string          `json:"number"`
	Status             Status          `json:"status" db:",default"`
	IssuedOn           date.Date       `json:"issued_on"`
	DueOn              date.Date       `json:"due_on"`
	Notes              *string         `json:"notes"`
	Total              numeric.Decimal `json:"total" db:",default"`
	PaidAt             *time.Time      `json:"paid_at"`
	Tax                numeric.Decimal `json:"tax" db:",default"`
	PDFURL             *string         `json:"pdf_url" db:"pdf_url"`
	VoidedAt           *time.Time      `json:"voided_at"`
	VoidReason         *string         `json:"void_reason"`
	RecurringInvoiceID *int64          `json:"recurring_invoice_id"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
	Lines  []InvoiceLine  `json:"lines,omitzero" model:"has_many"`
}

func (i Invoice) IsPaid() bool {
	return i.Status == Paid
}

func (i Invoice) IsOpen() bool {
	return i.Status == Open
}

// AmountDue is the total with any tax a payment provider added.
func (i Invoice) AmountDue() numeric.Decimal {
	return i.Total.Add(i.Tax)
}

type InvoiceLine struct {
	ID             int64           `json:"id"`
	InvoiceID      int64           `json:"invoice_id"`
	Description    string          `json:"description"`
	Quantity       numeric.Decimal `json:"quantity"`
	UnitPrice      numeric.Decimal `json:"unit_price"`
	Amount         numeric.Decimal `json:"amount"`
	BillableItemID *int64          `json:"billable_item_id"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type Interval string

const (
	Monthly   Interval = "monthly"
	Quarterly Interval = "quarterly"
	Yearly    Interval = "yearly"
)

func (i Interval) Months() int {
	switch i {
	case Quarterly:
		return 3
	case Yearly:
		return 12
	default:
		return 1
	}
}

// RecurringInvoice is a plan that issues the same invoice every interval, such as a monthly
// managed services fee.
type RecurringInvoice struct {
	ID          int64      `json:"id"`
	ClientID    int64      `json:"client_id"`
	Interval    Interval   `json:"interval"`
	StartsOn    date.Date  `json:"starts_on"`
	IssuedCount int        `json:"issued_count" db:",default"`
	NextOn      date.Date  `json:"next_on"`
	EndsOn      *date.Date `json:"ends_on"`
	DueDays     int        `json:"due_days" db:",default"`
	Notes       *string    `json:"notes"`
	Active      bool       `json:"active" db:",default"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Client *models.Client         `json:"client,omitzero" model:"belongs_to"`
	Lines  []RecurringInvoiceLine `json:"lines,omitzero" model:"has_many"`
}

type RecurringInvoiceLine struct {
	ID                 int64           `json:"id"`
	RecurringInvoiceID int64           `json:"recurring_invoice_id"`
	Description        string          `json:"description"`
	Quantity           numeric.Decimal `json:"quantity"`
	UnitPrice          numeric.Decimal `json:"unit_price"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (l RecurringInvoiceLine) Amount() numeric.Decimal {
	return l.Quantity.Mul(l.UnitPrice)
}

// InvoiceIssued is dispatched once an invoice exists. Other modules may listen for it.
type InvoiceIssued struct {
	Invoice Invoice
}

// InvoicePaid is dispatched once an invoice is paid in full.
type InvoicePaid struct {
	Invoice Invoice
}

// InvoiceVoided is dispatched once an open invoice is voided.
type InvoiceVoided struct {
	Invoice Invoice
}
