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
	AmountPaid         numeric.Decimal `json:"amount_paid" db:",default"`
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

// Balance is what is still owed after the payments recorded so far.
func (i Invoice) Balance() numeric.Decimal {
	return i.AmountDue().Sub(i.AmountPaid)
}

// PartlyPaid is an open invoice with at least one payment recorded against it.
func (i Invoice) PartlyPaid() bool {
	return i.IsOpen() && i.AmountPaid.Sign() > 0
}

type Method string

const (
	Check        Method = "check"
	Cash         Method = "cash"
	BankTransfer Method = "bank_transfer"
	OtherMethod  Method = "other"
	// Online is a payment a payment provider collected, such as a card or ACH payment on Stripe's
	// hosted invoice page.
	Online Method = "online"
)

func (m Method) Label() string {
	switch m {
	case Check:
		return "Check"
	case Cash:
		return "Cash"
	case BankTransfer:
		return "ACH or bank transfer"
	case Online:
		return "Online"
	default:
		return "Other"
	}
}

// Payment is money received against an invoice. An invoice may take several, such as a deposit
// and then the rest. Memo is for staff only and never shown to the client.
type Payment struct {
	ID           int64           `json:"id"`
	InvoiceID    int64           `json:"invoice_id"`
	Amount       numeric.Decimal `json:"amount"`
	Method       Method          `json:"method"`
	Reference    *string         `json:"reference"`
	PaidOn       date.Date       `json:"paid_on"`
	Memo         *string         `json:"memo"`
	RecordedByID *int64          `json:"recorded_by_id"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

func (Payment) TableName() string { return "invoice_payments" }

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

// PaymentRecorded is dispatched for every payment, partial or final. Invoice reflects the payment.
type PaymentRecorded struct {
	Invoice Invoice
	Payment Payment
}

// InvoicePaid is dispatched once an invoice is paid in full.
type InvoicePaid struct {
	Invoice Invoice
}

// InvoiceVoided is dispatched once an open invoice is voided.
type InvoiceVoided struct {
	Invoice Invoice
}
