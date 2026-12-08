package invoicing

import (
	"context"

	"tradehall/core/catalog"
)

func (*Invoicing) Events() []catalog.Kind {
	invoice := map[string]any{
		"id": 42, "client_id": 7, "number": "INV-00042", "status": "open", "issued_on": "2026-12-01",
		"due_on": "2026-12-31", "total": "650.00", "amount_paid": "0.00", "notes": nil, "recurring_invoice_id": nil,
	}
	paid := map[string]any{}
	for key, value := range invoice {
		paid[key] = value
	}
	paid["status"], paid["paid_at"], paid["amount_paid"] = "paid", "2026-12-05T14:03:00Z", "650.00"
	voided := map[string]any{}
	for key, value := range invoice {
		voided[key] = value
	}
	voided["status"], voided["voided_at"], voided["void_reason"] = "void", "2026-12-05T14:03:00Z", "Billed to the wrong client"
	partly := map[string]any{}
	for key, value := range invoice {
		partly[key] = value
	}
	partly["amount_paid"] = "400.00"
	payment := map[string]any{
		"id": 12, "invoice_id": 42, "amount": "400.00", "method": "check", "reference": "1047",
		"paid_on": "2026-12-04", "memo": "Mailed with a note about the March visit", "recorded_by_id": 1,
	}
	quote := map[string]any{
		"id": 9, "client_id": 7, "number": "Q-00009", "status": "sent", "issued_on": "2026-12-01",
		"expires_on": "2026-12-31", "due_days": 30, "total": "1200.00", "notes": nil, "invoice_id": nil,
	}
	answered := func(status string, invoiceID any) map[string]any {
		copied := map[string]any{}
		for key, value := range quote {
			copied[key] = value
		}
		copied["status"], copied["answered_at"], copied["invoice_id"] = status, "2026-12-05T14:03:00Z", invoiceID

		return copied
	}

	return []catalog.Kind{
		{
			Key:         "invoicing.invoice_issued",
			Module:      "invoicing",
			Label:       "Invoice issued",
			Description: "An invoice was issued, by hand, from unbilled work, or by a recurring plan.",
			Example:     map[string]any{"invoice": invoice},
		},
		{
			Key:    "invoicing.payment_recorded",
			Module: "invoicing",
			Label:  "Payment recorded",
			Description: "A payment was applied to an invoice: a check, cash, ACH or bank transfer, or other payment " +
				"staff recorded, or an online payment. method is check, cash, bank_transfer, other, or online. " +
				"invoice.amount_paid includes this payment; when it clears the balance, invoice_paid follows.",
			Example: map[string]any{"invoice": partly, "payment": payment},
		},
		{
			Key:         "invoicing.invoice_paid",
			Module:      "invoicing",
			Label:       "Invoice paid",
			Description: "An invoice was paid in full, by any payment method.",
			Example:     map[string]any{"invoice": paid},
		},
		{
			Key:    "invoicing.invoice_overdue",
			Module: "invoicing",
			Label:  "Invoice overdue",
			Description: "An open invoice reached one of the overdue reminder days in Settings > Invoicing (1, 7, 14, " +
				"and 30 days late by default). It fires once per reminder day, even while Stripe sends the emails.",
			Example: map[string]any{"invoice": invoice, "days_overdue": 7},
		},
		{
			Key:         "invoicing.invoice_voided",
			Module:      "invoicing",
			Label:       "Invoice voided",
			Description: "An open invoice was voided (cancelled), in Tradehall or in Stripe. void_reason is shown to the client.",
			Example:     map[string]any{"invoice": voided},
		},
		{
			Key:         "invoicing.quote_sent",
			Module:      "invoicing",
			Label:       "Quote sent",
			Description: "A quote was sent to a client to accept or decline in the portal.",
			Example:     map[string]any{"quote": quote},
		},
		{
			Key:         "invoicing.quote_accepted",
			Module:      "invoicing",
			Label:       "Quote accepted",
			Description: "A client accepted a quote, which issued the invoice in invoice.",
			Example:     map[string]any{"quote": answered("accepted", 43), "invoice": invoice},
		},
		{
			Key:         "invoicing.quote_declined",
			Module:      "invoicing",
			Label:       "Quote declined",
			Description: "A client declined a quote.",
			Example:     map[string]any{"quote": answered("declined", nil)},
		},
	}
}

func publishIssued(ctx context.Context, e InvoiceIssued) error {
	return catalog.Publish(ctx, "invoicing.invoice_issued", &e.Invoice.ClientID, map[string]any{"invoice": e.Invoice})
}

func publishPayment(ctx context.Context, e PaymentRecorded) error {
	return catalog.Publish(ctx, "invoicing.payment_recorded", &e.Invoice.ClientID, map[string]any{"invoice": e.Invoice, "payment": e.Payment})
}

func publishPaid(ctx context.Context, e InvoicePaid) error {
	return catalog.Publish(ctx, "invoicing.invoice_paid", &e.Invoice.ClientID, map[string]any{"invoice": e.Invoice})
}

func publishVoided(ctx context.Context, e InvoiceVoided) error {
	return catalog.Publish(ctx, "invoicing.invoice_voided", &e.Invoice.ClientID, map[string]any{"invoice": e.Invoice})
}

func publishQuoteSent(ctx context.Context, e QuoteSent) error {
	return catalog.Publish(ctx, "invoicing.quote_sent", &e.Quote.ClientID, map[string]any{"quote": e.Quote})
}

func publishQuoteAccepted(ctx context.Context, e QuoteAccepted) error {
	return catalog.Publish(ctx, "invoicing.quote_accepted", &e.Quote.ClientID, map[string]any{"quote": e.Quote, "invoice": e.Invoice})
}

func publishQuoteDeclined(ctx context.Context, e QuoteDeclined) error {
	return catalog.Publish(ctx, "invoicing.quote_declined", &e.Quote.ClientID, map[string]any{"quote": e.Quote})
}

func publishOverdue(ctx context.Context, e InvoiceOverdue) error {
	return catalog.Publish(ctx, "invoicing.invoice_overdue", &e.Invoice.ClientID, map[string]any{
		"invoice": e.Invoice, "days_overdue": e.DaysOverdue,
	})
}
