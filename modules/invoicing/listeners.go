package invoicing

import (
	"context"
	"fmt"

	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/urls"

	"tradehall/core"
	"tradehall/core/activity"
	"tradehall/core/mailers"
	"tradehall/core/models"
)

// What emails about invoicing records are filed under, for open and click tracking.
const (
	TrackedInvoice = "invoice"
	TrackedQuote   = "quote"
)

type IssuedMail struct {
	InvoiceID int64
	Business  string
	Number    string
	Total     string
	DueOn     string
	URL       string
}

func (m IssuedMail) Build() mail.Message {
	return mailers.Track(mail.Message{
		Subject: fmt.Sprintf("Invoice %s from %s", m.Number, m.Business),
		View:    "invoicing::mail.issued",
		Data:    m,
	}, TrackedInvoice, m.InvoiceID)
}

type ReceiptMail struct {
	Business string
	Number   string
	Total    string
	URL      string
}

func (m ReceiptMail) Build() mail.Message {
	return mail.Message{
		Subject: "Payment received for " + m.Number,
		View:    "invoicing::mail.receipt",
		Data:    m,
	}
}

func recordIssued(ctx context.Context, e InvoiceIssued) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Invoice.ClientID,
		Module:          "invoicing",
		Description:     fmt.Sprintf("Invoice %s issued for $%s", e.Invoice.Number, e.Invoice.Total),
		URL:             invoicePath(e.Invoice),
		VisibleToClient: true,
	})

	return err
}

// Courier is a module that emails issued invoices and payment receipts itself, such as a payment
// provider whose invoices the provider sends. While one delivers, invoicing sends neither email,
// so clients don't get two.
type Courier interface {
	DeliversInvoices(ctx context.Context) bool
}

func couriered(ctx context.Context) bool {
	for _, module := range core.RegistryFrom(ctx).Modules() {
		if courier, ok := module.(Courier); ok && courier.DeliversInvoices(ctx) {
			return true
		}
	}

	return false
}

func emailIssued(ctx context.Context, e InvoiceIssued) error {
	if couriered(ctx) {
		return nil
	}

	recipients, err := models.BillingRecipients(ctx, e.Invoice.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return mail.To(recipients...).Queue(ctx, IssuedMail{
		InvoiceID: e.Invoice.ID,
		Business:  config.From(ctx).App.Name,
		Number:    e.Invoice.Number,
		Total:     e.Invoice.Total.Round(2).String(),
		DueOn:     e.Invoice.DueOn.String(),
		URL:       portalURL(ctx, e.Invoice),
	})
}

// recordPayment notes each payment on the client's activity. Online payments are left to the
// payment provider, which records its own entry.
func recordPayment(ctx context.Context, e PaymentRecorded) error {
	if e.Payment.Method == Online {
		return nil
	}

	description := fmt.Sprintf("%s payment of %s received for %s", e.Payment.Method.Label(), money(e.Payment.Amount), e.Invoice.Number)
	if e.Payment.Method == Check && e.Payment.Reference != nil {
		description = fmt.Sprintf("Check #%s for %s received for %s", *e.Payment.Reference, money(e.Payment.Amount), e.Invoice.Number)
	}
	if e.Invoice.IsOpen() {
		description += fmt.Sprintf(", %s still due", money(e.Invoice.Balance()))
	}
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Invoice.ClientID,
		Module:          "invoicing",
		Description:     description,
		URL:             invoicePath(e.Invoice),
		VisibleToClient: true,
	})

	return err
}

func recordPaid(ctx context.Context, e InvoicePaid) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Invoice.ClientID,
		Module:          "invoicing",
		Description:     fmt.Sprintf("%s paid in full (%s)", e.Invoice.Number, money(e.Invoice.AmountDue())),
		URL:             invoicePath(e.Invoice),
		VisibleToClient: true,
	})

	return err
}

func emailReceipt(ctx context.Context, e InvoicePaid) error {
	if couriered(ctx) {
		return nil
	}

	recipients, err := models.BillingRecipients(ctx, e.Invoice.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return mail.To(recipients...).Queue(ctx, ReceiptMail{
		Business: config.From(ctx).App.Name,
		Number:   e.Invoice.Number,
		Total:    e.Invoice.Total.Round(2).String(),
		URL:      portalURL(ctx, e.Invoice),
	})
}

func recordVoided(ctx context.Context, e InvoiceVoided) error {
	description := fmt.Sprintf("Invoice %s voided", e.Invoice.Number)
	if e.Invoice.VoidReason != nil {
		description += ": " + *e.Invoice.VoidReason
	}
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Invoice.ClientID,
		Module:          "invoicing",
		Description:     description,
		URL:             invoicePath(e.Invoice),
		VisibleToClient: true,
	})

	return err
}

func invoicePath(invoice Invoice) string {
	return fmt.Sprintf("/invoices/%d", invoice.ID)
}

func portalURL(ctx context.Context, invoice Invoice) string {
	return urls.To(ctx, fmt.Sprintf("/portal/invoices/%d", invoice.ID))
}
