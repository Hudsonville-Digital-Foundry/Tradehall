package stripe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"tradehall/core/activity"
	"tradehall/modules/invoicing"
)

// queuePartialPayment sends a payment recorded in Tradehall that leaves part of the invoice due,
// such as a deposit by check, to the invoice's Stripe invoice, so Stripe's hosted page and
// reminders ask only for the rest. The payment that clears the balance goes through
// markPaidOutOfBand instead.
func queuePartialPayment(ctx context.Context, e invoicing.PaymentRecorded) error {
	if !settingsReady(ctx) || e.Payment.Method == invoicing.Online || !e.Invoice.IsOpen() {
		return nil
	}

	_, err := queue.Dispatch(ctx, ReportPayment{PaymentID: e.Payment.ID})

	return err
}

// ReportPayment records an offline payment on Stripe as a Payment Record and attaches it to the
// Stripe invoice, which lowers what Stripe asks for. It is safe to run more than once.
type ReportPayment struct {
	PaymentID int64
}

func (ReportPayment) JobName() string { return "stripe.report-payment" }

func (ReportPayment) JobOptions() queue.Options {
	return queue.Options{Tries: 5, Backoff: []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}}
}

func (j ReportPayment) Handle(ctx context.Context) error {
	payment, err := model.Find[invoicing.Payment](ctx, j.PaymentID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	invoice, err := model.Find[invoicing.Invoice](ctx, payment.InvoiceID)
	if err != nil {
		return err
	}

	err = reportPayment(ctx, invoice, payment)

	// A refusal won't change on a retry. Say so on the client's activity, so staff know Stripe
	// still asks for the full amount, and stop.
	var refused *Refused
	if errors.As(err, &refused) && refused.Status < 500 && refused.Status != http.StatusTooManyRequests {
		_, err = activity.Record(ctx, activity.Entry{
			ClientID:    invoice.ClientID,
			Module:      "stripe",
			Description: fmt.Sprintf("Stripe didn't take the %s payment on %s: %s", payment.Method.Label(), invoice.Number, refused.Message),
			URL:         fmt.Sprintf("/invoices/%d", invoice.ID),
		})
	}

	return err
}

func reportPayment(ctx context.Context, invoice invoicing.Invoice, payment invoicing.Payment) error {
	synced, err := model.Query[SyncedInvoice]().WhereEq("invoice_id", invoice.ID).First(ctx)
	if db.IsNotFound(err) || (err == nil && synced.Status != Open) {
		return nil
	} else if err != nil {
		return err
	}
	customer, err := customerFor(ctx, invoice.ClientID)
	if err != nil {
		return err
	}

	at := strconv.FormatInt(payment.PaidOn.In(time.UTC).Unix(), 10)
	reference := fmt.Sprintf("tradehall-payment-%d", payment.ID)
	if payment.Reference != nil && *payment.Reference != "" {
		reference = *payment.Reference
	}
	record, err := post(ctx, "/payment_records/report_payment", url.Values{
		"amount_requested[value]":                      {strconv.FormatInt(cents(payment.Amount), 10)},
		"amount_requested[currency]":                   {settings(ctx).Currency},
		"customer_details[customer]":                   {customer.CustomerID},
		"description":                                  {fmt.Sprintf("%s payment on %s", payment.Method.Label(), invoice.Number)},
		"initiated_at":                                 {at},
		"outcome":                                      {"guaranteed"},
		"guaranteed[guaranteed_at]":                    {at},
		"payment_method_details[type]":                 {"custom"},
		"payment_method_details[custom][display_name]": {payment.Method.Label()},
		"processor_details[type]":                      {"custom"},
		"processor_details[custom][payment_reference]": {reference},
		"metadata[tradehall_payment_id]":               {id(payment.ID)},
		"metadata[tradehall_invoice_id]":               {id(invoice.ID)},
	}, fmt.Sprintf("tradehall-payment-%d-record", payment.ID))
	if err != nil {
		return err
	}

	_, err = post(ctx, "/invoices/"+synced.StripeID+"/attach_payment", url.Values{"payment_record": {record.String("id")}},
		fmt.Sprintf("tradehall-payment-%d-attach", payment.ID))

	return err
}
