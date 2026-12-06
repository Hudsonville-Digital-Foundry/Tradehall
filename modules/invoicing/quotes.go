package invoicing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

type QuoteStatus string

const (
	// Sent is a quote waiting on the client. Past its expiry date it can no longer be accepted.
	Sent     QuoteStatus = "sent"
	Accepted QuoteStatus = "accepted"
	Declined QuoteStatus = "declined"
	// Withdrawn is a quote staff took back before the client answered.
	Withdrawn QuoteStatus = "withdrawn"
)

// Quote is an estimate a client accepts or declines in the portal. Accepting it issues an
// invoice with the same lines, which then goes out like any other invoice.
type Quote struct {
	ID         int64           `json:"id"`
	ClientID   int64           `json:"client_id"`
	Number     string          `json:"number"`
	Status     QuoteStatus     `json:"status" db:",default"`
	IssuedOn   date.Date       `json:"issued_on"`
	ExpiresOn  date.Date       `json:"expires_on"`
	DueDays    int             `json:"due_days" db:",default"`
	Notes      *string         `json:"notes"`
	Total      numeric.Decimal `json:"total" db:",default"`
	AnsweredAt *time.Time      `json:"answered_at"`
	AnsweredBy *int64          `json:"answered_by"`
	InvoiceID  *int64          `json:"invoice_id"`
	// AnswerURL is where the client answers the quote instead of on the quote itself, such as the
	// proposal it prices. Such a quote isn't emailed on its own.
	AnswerURL *string   `json:"answer_url" db:"answer_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

type QuoteLine struct {
	ID          int64           `json:"id"`
	QuoteID     int64           `json:"quote_id"`
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
	Amount      numeric.Decimal `json:"amount"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// IsExpired reports whether a sent quote is past its expiry date on the given day.
func (q Quote) IsExpired(today date.Date) bool {
	return q.Status == Sent && today.After(q.ExpiresOn)
}

// CanBeAnswered reports whether the client may still accept or decline the quote.
func (q Quote) CanBeAnswered(today date.Date) bool {
	return q.Status == Sent && !q.IsExpired(today)
}

// QuoteSent is dispatched once a quote is sent to the client.
type QuoteSent struct {
	Quote Quote
}

// QuoteAccepted is dispatched once a client accepts a quote, after its invoice is issued.
type QuoteAccepted struct {
	Quote   Quote
	Invoice Invoice
}

// QuoteDeclined is dispatched once a client declines a quote.
type QuoteDeclined struct {
	Quote Quote
}

var (
	ErrQuoteClosed  = errors.New("this quote was already answered or withdrawn")
	ErrQuoteExpired = errors.New("this quote has expired")
)

func createQuotesTables(ctx context.Context) error {
	err := schema.Create(ctx, "quotes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("number").Unique()
		table.String("status").Default("sent")
		table.Date("issued_on")
		table.Date("expires_on")
		table.Integer("due_days").Default(30)
		table.Text("notes").Nullable()
		table.Decimal("total", 12, 2).Default(0)
		table.Timestamp("answered_at").Nullable()
		table.ForeignID("answered_by").Nullable().References("users").NullOnDelete()
		table.ForeignID("invoice_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()

		table.Index("client_id", "status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "quote_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("quote_id").Constrained().CascadeOnDelete()
		table.String("description")
		table.Decimal("quantity", 10, 2)
		table.Decimal("unit_price", 12, 2)
		table.Decimal("amount", 12, 2)
		table.Timestamps()
	})
}

type QuoteDraft struct {
	ClientID  int64
	IssuedOn  date.Date
	ExpiresOn date.Date
	// DueDays is how long the client has to pay the invoice accepting the quote issues.
	DueDays int
	Notes   *string
	Lines   []Line
	// AnswerURL makes the quote part of another record the client answers, such as a proposal.
	AnswerURL *string
}

// SendQuote creates a quote and sends it to the client.
func SendQuote(ctx context.Context, draft QuoteDraft) (Quote, error) {
	var quote Quote

	err := db.Transaction(ctx, func(ctx context.Context) error {
		issued, err := model.Query[Quote]().Count(ctx)
		if err != nil {
			return err
		}

		quote = Quote{
			ClientID:  draft.ClientID,
			Number:    fmt.Sprintf("Q-%05d", issued+1),
			IssuedOn:  draft.IssuedOn,
			ExpiresOn: draft.ExpiresOn,
			DueDays:   max(draft.DueDays, 0),
			Notes:     draft.Notes,
			AnswerURL: draft.AnswerURL,
		}
		if quote.DueDays == 0 {
			quote.DueDays = 30
		}
		if err := model.Create(ctx, &quote); err != nil {
			return err
		}

		total := numeric.FromInt(0)
		for _, line := range draft.Lines {
			amount := line.Quantity.Mul(line.UnitPrice)
			total = total.Add(amount)

			err := model.Create(ctx, &QuoteLine{
				QuoteID:     quote.ID,
				Description: line.Description,
				Quantity:    line.Quantity,
				UnitPrice:   line.UnitPrice,
				Amount:      amount,
			})
			if err != nil {
				return err
			}
		}

		if err := model.Update(ctx, &quote, db.Values{"total": total}); err != nil {
			return err
		}

		return event.Dispatch(ctx, QuoteSent{Quote: quote})
	})

	return quote, err
}

// AcceptQuote records the client's acceptance and issues the invoice for the quote's lines.
func AcceptQuote(ctx context.Context, quote *Quote, by *models.User) (Invoice, error) {
	var invoice Invoice
	if err := answerable(ctx, *quote); err != nil {
		return invoice, err
	}

	lines, err := quoteLines(ctx, *quote)
	if err != nil {
		return invoice, err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		today := date.Today(ctx)
		draft := Draft{ClientID: quote.ClientID, IssuedOn: today, DueOn: today.AddDays(quote.DueDays), Notes: quote.Notes}
		for _, line := range lines {
			draft.Lines = append(draft.Lines, Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
		}

		if invoice, err = Issue(ctx, draft); err != nil {
			return err
		}

		err := model.Update(ctx, quote, db.Values{
			"status": Accepted, "answered_at": date.Now(ctx), "answered_by": by.ID, "invoice_id": invoice.ID,
		})
		if err != nil {
			return err
		}

		return event.Dispatch(ctx, QuoteAccepted{Quote: *quote, Invoice: invoice})
	})

	return invoice, err
}

// DeclineQuote records that the client turned the quote down.
func DeclineQuote(ctx context.Context, quote *Quote, by *models.User) error {
	if err := answerable(ctx, *quote); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, quote, db.Values{"status": Declined, "answered_at": date.Now(ctx), "answered_by": by.ID})
		if err != nil {
			return err
		}

		return event.Dispatch(ctx, QuoteDeclined{Quote: *quote})
	})
}

// WithdrawQuote takes back a quote the client hasn't answered.
func WithdrawQuote(ctx context.Context, quote *Quote) error {
	if quote.Status != Sent {
		return ErrQuoteClosed
	}

	return model.Update(ctx, quote, db.Values{"status": Withdrawn})
}

func answerable(ctx context.Context, quote Quote) error {
	if quote.Status != Sent {
		return ErrQuoteClosed
	}
	if quote.IsExpired(date.Today(ctx)) {
		return ErrQuoteExpired
	}

	return nil
}

func quoteLines(ctx context.Context, quote Quote) ([]QuoteLine, error) {
	return model.Query[QuoteLine]().WhereEq("quote_id", quote.ID).OrderBy("id").Get(ctx)
}

func addQuoteAnswerURL(ctx context.Context) error {
	return schema.Alter(ctx, "quotes", func(table *schema.Blueprint) {
		table.String("answer_url").Nullable()
	})
}
