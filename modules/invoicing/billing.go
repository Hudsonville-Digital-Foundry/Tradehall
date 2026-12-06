package invoicing

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	corebilling "tradehall/core/billing"
)

type Line struct {
	Description    string
	Quantity       numeric.Decimal
	UnitPrice      numeric.Decimal
	BillableItemID *int64
}

type Draft struct {
	ClientID int64
	IssuedOn date.Date
	DueOn    date.Date
	Notes    *string
	Lines    []Line
}

// Issue creates an invoice from a draft and announces it.
func Issue(ctx context.Context, draft Draft) (Invoice, error) {
	var invoice Invoice

	err := db.Transaction(ctx, func(ctx context.Context) error {
		number, err := nextNumber(ctx)
		if err != nil {
			return err
		}

		invoice = Invoice{
			ClientID: draft.ClientID,
			Number:   number,
			IssuedOn: draft.IssuedOn,
			DueOn:    draft.DueOn,
			Notes:    draft.Notes,
		}
		if err := model.Create(ctx, &invoice); err != nil {
			return err
		}

		total := numeric.FromInt(0)
		for _, line := range draft.Lines {
			amount := line.Quantity.Mul(line.UnitPrice)
			total = total.Add(amount)

			err := model.Create(ctx, &InvoiceLine{
				InvoiceID:      invoice.ID,
				Description:    line.Description,
				Quantity:       line.Quantity,
				UnitPrice:      line.UnitPrice,
				Amount:         amount,
				BillableItemID: line.BillableItemID,
			})
			if err != nil {
				return err
			}
		}

		if err := model.Update(ctx, &invoice, db.Values{"total": total}); err != nil {
			return err
		}

		return event.Dispatch(ctx, InvoiceIssued{Invoice: invoice})
	})

	return invoice, err
}

// InvoiceUnbilled invoices every unbilled item another module recorded for the client. It returns
// nil when there is nothing to invoice.
func InvoiceUnbilled(ctx context.Context, clientID int64, issuedOn date.Date) (*Invoice, error) {
	items, err := corebilling.Unbilled(ctx, clientID)
	if err != nil || len(items) == 0 {
		return nil, err
	}

	var invoice Invoice
	err = db.Transaction(ctx, func(ctx context.Context) error {
		draft := Draft{ClientID: clientID, IssuedOn: issuedOn, DueOn: issuedOn.AddDays(30)}
		ids := make([]int64, 0, len(items))
		for _, item := range items {
			draft.Lines = append(draft.Lines, Line{
				Description:    item.Description,
				Quantity:       item.Quantity,
				UnitPrice:      item.UnitPrice,
				BillableItemID: &item.ID,
			})
			ids = append(ids, item.ID)
		}

		if invoice, err = Issue(ctx, draft); err != nil {
			return err
		}

		return corebilling.MarkBilled(ctx, ids, invoice.Number)
	})
	if err != nil {
		return nil, err
	}

	return &invoice, nil
}

// ErrNotOpen is returned when an invoice that is paid or void is voided.
var ErrNotOpen = errors.New("only an open invoice can be voided")

// VoidInvoice withdraws an open invoice. Its number stays used and the invoice stays on record,
// and the billable work it billed goes back to unbilled for the next invoice. Voiding a void
// invoice changes nothing, so payment providers may call this from a webhook.
func VoidInvoice(ctx context.Context, invoice *Invoice, reason string) error {
	if invoice.Status == Void {
		return nil
	}
	if !invoice.IsOpen() {
		return ErrNotOpen
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"status": Void, "voided_at": date.Now(ctx)}
		if reason != "" {
			values["void_reason"] = reason
		}
		if err := model.Update(ctx, invoice, values); err != nil {
			return err
		}
		if err := corebilling.Release(ctx, invoice.Number); err != nil {
			return err
		}

		return event.Dispatch(ctx, InvoiceVoided{Invoice: *invoice})
	})
}

// MarkPaid records that the invoice is paid. Paying an invoice twice changes nothing, so payment
// providers may call this from both their return page and their webhook.
func MarkPaid(ctx context.Context, invoice *Invoice) error {
	if invoice.IsPaid() {
		return nil
	}
	if invoice.Status == Void {
		return errors.New("a void invoice can't be paid")
	}

	err := model.Update(ctx, invoice, db.Values{"status": Paid, "paid_at": date.Now(ctx)})
	if err != nil {
		return err
	}

	return event.Dispatch(ctx, InvoicePaid{Invoice: *invoice})
}

func nextNumber(ctx context.Context) (string, error) {
	issued, err := model.Query[Invoice]().Count(ctx)

	return fmt.Sprintf("INV-%05d", issued+1), err
}

// Document is what a payment provider produced for an invoice: a PDF to link to in place of
// Tradehall's print page, and the tax it calculated on top of the total.
type Document struct {
	PDFURL string
	Tax    numeric.Decimal
}

// AttachDocument stores a provider's document for the invoice.
func AttachDocument(ctx context.Context, invoice *Invoice, document Document) error {
	values := db.Values{"tax": document.Tax}
	if document.PDFURL != "" {
		values["pdf_url"] = document.PDFURL
	}

	return model.Update(ctx, invoice, values)
}
