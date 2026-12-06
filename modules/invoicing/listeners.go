package invoicing

import (
	"context"
	"fmt"

	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/urls"

	"tradehall/core/activity"
	"tradehall/core/models"
)

type IssuedMail struct {
	Business string
	Number   string
	Total    string
	DueOn    string
	URL      string
}

func (m IssuedMail) Build() mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("Invoice %s from %s", m.Number, m.Business),
		View:    "invoicing::mail.issued",
		Data:    m,
	}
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

func emailIssued(ctx context.Context, e InvoiceIssued) error {
	recipients, err := models.Recipients(ctx, e.Invoice.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return mail.To(recipients...).Queue(ctx, IssuedMail{
		Business: config.From(ctx).App.Name,
		Number:   e.Invoice.Number,
		Total:    e.Invoice.Total.String(),
		DueOn:    e.Invoice.DueOn.String(),
		URL:      portalURL(ctx, e.Invoice),
	})
}

func recordPaid(ctx context.Context, e InvoicePaid) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Invoice.ClientID,
		Module:          "invoicing",
		Description:     fmt.Sprintf("Payment of $%s received for %s", e.Invoice.Total, e.Invoice.Number),
		URL:             invoicePath(e.Invoice),
		VisibleToClient: true,
	})

	return err
}

func emailReceipt(ctx context.Context, e InvoicePaid) error {
	recipients, err := models.Recipients(ctx, e.Invoice.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return mail.To(recipients...).Queue(ctx, ReceiptMail{
		Business: config.From(ctx).App.Name,
		Number:   e.Invoice.Number,
		Total:    e.Invoice.Total.String(),
		URL:      portalURL(ctx, e.Invoice),
	})
}

func invoicePath(invoice Invoice) string {
	return fmt.Sprintf("/invoices/%d", invoice.ID)
}

func portalURL(ctx context.Context, invoice Invoice) string {
	return urls.To(ctx, fmt.Sprintf("/portal/invoices/%d", invoice.ID))
}
