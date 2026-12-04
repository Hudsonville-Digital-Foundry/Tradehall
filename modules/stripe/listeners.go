package stripe

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"tradehall/modules/invoicing"
)

// queueAutopay charges a new invoice to the saved card of a client with autopay on.
func queueAutopay(ctx context.Context, e invoicing.InvoiceIssued) error {
	customer, err := model.Query[Customer]().WhereEq("client_id", e.Invoice.ClientID).First(ctx)
	if db.IsNotFound(err) || (err == nil && !customer.Autopay) {
		return nil
	} else if err != nil {
		return err
	}

	_, err = queue.Dispatch(ctx, ChargeInvoice{InvoiceID: e.Invoice.ID})

	return err
}

// ChargeInvoice charges an invoice to the client's saved card. It runs once: a decline is recorded,
// and retrying could charge twice.
type ChargeInvoice struct {
	InvoiceID int64
}

func (ChargeInvoice) JobName() string { return "stripe.charge-invoice" }

func (j ChargeInvoice) Handle(ctx context.Context) error {
	invoice, err := model.Find[invoicing.Invoice](ctx, j.InvoiceID)
	if err != nil {
		return err
	}

	return ChargeAutopay(ctx, invoice)
}
