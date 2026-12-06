package invoicing

import (
	"context"
	"fmt"

	"tradehall/core/signals"
)

// Signals wake agents set to act on them, such as one that thanks a client for paying or follows
// up on an overdue invoice. Each names the records the agent can look up with tools.

func signalPaid(ctx context.Context, e InvoicePaid) error {
	summary := fmt.Sprintf("Invoice %s for %s was paid in full.", e.Invoice.Number, money(e.Invoice.Total))

	return signals.Send(ctx, "invoicing.invoice_paid", &e.Invoice.ClientID, summary, map[string]any{"invoice_id": e.Invoice.ID})
}

func signalOverdue(ctx context.Context, e InvoiceOverdue) error {
	summary := fmt.Sprintf("Invoice %s is %d days overdue with %s still due.", e.Invoice.Number, e.DaysOverdue, money(e.Invoice.Balance()))

	return signals.Send(ctx, "invoicing.invoice_overdue", &e.Invoice.ClientID, summary, map[string]any{
		"invoice_id": e.Invoice.ID, "days_overdue": e.DaysOverdue,
	})
}

func signalQuoteAccepted(ctx context.Context, e QuoteAccepted) error {
	summary := fmt.Sprintf("The client accepted quote %s, which issued invoice %s.", e.Quote.Number, e.Invoice.Number)

	return signals.Send(ctx, "invoicing.quote_accepted", &e.Quote.ClientID, summary, map[string]any{
		"quote_id": e.Quote.ID, "invoice_id": e.Invoice.ID,
	})
}

func signalQuoteDeclined(ctx context.Context, e QuoteDeclined) error {
	summary := fmt.Sprintf("The client declined quote %s.", e.Quote.Number)

	return signals.Send(ctx, "invoicing.quote_declined", &e.Quote.ClientID, summary, map[string]any{"quote_id": e.Quote.ID})
}
