package invoicing

import (
	"context"

	"tradehall/core/catalog"
)

func (*Invoicing) Events() []catalog.Kind {
	invoice := map[string]any{
		"id": 42, "client_id": 7, "number": "INV-00042", "status": "open", "issued_on": "2026-12-01",
		"due_on": "2026-12-31", "total": "650.00", "notes": nil, "recurring_invoice_id": nil,
	}
	paid := map[string]any{}
	for key, value := range invoice {
		paid[key] = value
	}
	paid["status"], paid["paid_at"] = "paid", "2026-12-05T14:03:00Z"

	return []catalog.Kind{
		{
			Key:         "invoicing.invoice_issued",
			Module:      "invoicing",
			Label:       "Invoice issued",
			Description: "An invoice was issued, by hand, from unbilled work, or by a recurring plan.",
			Example:     map[string]any{"invoice": invoice},
		},
		{
			Key:         "invoicing.invoice_paid",
			Module:      "invoicing",
			Label:       "Invoice paid",
			Description: "An invoice was paid in full, by any payment method.",
			Example:     map[string]any{"invoice": paid},
		},
	}
}

func publishIssued(ctx context.Context, e InvoiceIssued) error {
	return catalog.Publish(ctx, "invoicing.invoice_issued", &e.Invoice.ClientID, map[string]any{"invoice": e.Invoice})
}

func publishPaid(ctx context.Context, e InvoicePaid) error {
	return catalog.Publish(ctx, "invoicing.invoice_paid", &e.Invoice.ClientID, map[string]any{"invoice": e.Invoice})
}
