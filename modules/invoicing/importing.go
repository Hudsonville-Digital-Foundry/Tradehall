package invoicing

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/core/tools"
)

// History is an invoice another system already issued, such as PayPal.
type History struct {
	Draft
	Number string
	Status Status
	// ClosedOn is when it was paid or voided, if known.
	ClosedOn   *date.Date
	VoidReason *string
}

// ErrNumberTaken is returned when an imported invoice's number is already on record, so an import
// can be run again without duplicating anything.
var ErrNumberTaken = errors.New("an invoice with that number already exists")

// Import records a past invoice under its own number and dates. It dispatches no events: the client
// was billed elsewhere, so nothing may email them, sync to a payment provider, or run automations.
func Import(ctx context.Context, history History) (Invoice, error) {
	invoice := Invoice{
		ClientID: history.ClientID,
		Number:   history.Number,
		Status:   history.Status,
		IssuedOn: history.IssuedOn,
		DueOn:    history.DueOn,
		Notes:    history.Notes,
	}
	if history.ClosedOn != nil {
		// Midday keeps the calendar date the same in every American and European time zone.
		closedAt := history.ClosedOn.In(time.UTC).Add(12 * time.Hour)
		switch history.Status {
		case Paid:
			invoice.PaidAt = &closedAt
		case Void:
			invoice.VoidedAt = &closedAt
		}
	}
	if history.Status == Void {
		invoice.VoidReason = history.VoidReason
	}

	invoice.Total = numeric.FromInt(0)
	for _, line := range history.Lines {
		invoice.Total = invoice.Total.Add(line.Quantity.Mul(line.UnitPrice))
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		taken, err := model.Query[Invoice]().WhereEq("number", history.Number).Count(ctx)
		if err != nil {
			return err
		}
		if taken > 0 {
			return ErrNumberTaken
		}

		if err := model.Create(ctx, &invoice); err != nil {
			return err
		}
		for _, line := range history.Lines {
			err := model.Create(ctx, &InvoiceLine{
				InvoiceID:   invoice.ID,
				Description: line.Description,
				Quantity:    line.Quantity,
				UnitPrice:   line.UnitPrice,
				Amount:      line.Quantity.Mul(line.UnitPrice),
			})
			if err != nil {
				return err
			}
		}

		return nil
	})

	return invoice, err
}

func importToolDefinition() tools.Tool {
	day := map[string]any{"type": "string", "description": "YYYY-MM-DD"}

	return tools.Tool{
		Name: "invoicing_import_invoice", Module: "invoicing", Title: "Import a past invoice",
		Description: "Record an invoice that another system, such as PayPal, already sent, with its original number, " +
			"dates, and status. Nobody is emailed and no payment provider or automation runs. A number already on " +
			"record is refused, so an import can be run again. To bill a client, use invoicing_create_invoice.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"client_id": map[string]any{"type": "integer"},
				"number":    map[string]any{"type": "string", "description": "The original number. It can't start with INV-, which Tradehall uses."},
				"status":    map[string]any{"type": "string", "enum": []string{"open", "paid", "void"}},
				"issued_on": day,
				"due_on":    day,
				"closed_on": map[string]any{
					"type":        "string",
					"description": "YYYY-MM-DD it was paid or voided. Leave out if unknown.",
				},
				"void_reason": map[string]any{"type": "string", "description": "Shown to the client."},
				"notes":       map[string]any{"type": "string", "description": "Shown to the client."},
				"lines": map[string]any{
					"type":     "array",
					"minItems": 1,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"description": map[string]any{"type": "string"},
							"quantity":    map[string]any{"type": []string{"number", "string"}},
							"unit_price":  map[string]any{"type": []string{"number", "string"}},
						},
						"required": []string{"description", "quantity", "unit_price"},
					},
				},
			},
			"required": []string{"client_id", "number", "status", "issued_on", "due_on", "lines"},
		},
		Permission: manageInvoices, Effect: tools.Write, Run: importTool,
	}
}

type toolHistory struct {
	toolInvoice
	Number     string     `json:"number"`
	Status     Status     `json:"status"`
	IssuedOn   *date.Date `json:"issued_on"`
	ClosedOn   *date.Date `json:"closed_on"`
	VoidReason *string    `json:"void_reason"`
}

func importTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[toolHistory](call)
	if err != nil {
		return nil, err
	}

	number := strings.ToUpper(strings.TrimSpace(input.Number))
	today := date.Today(ctx)
	switch {
	case number == "":
		return nil, tools.InvalidInput("Give the invoice's original number.")
	case strings.HasPrefix(number, "INV-"):
		return nil, tools.InvalidInput("Numbers starting with INV- are Tradehall's own.")
	case input.Status != Open && input.Status != Paid && input.Status != Void:
		return nil, tools.InvalidInput("status must be open, paid, or void.")
	case input.IssuedOn == nil || input.DueOn == nil:
		return nil, tools.InvalidInput("Give issued_on and due_on.")
	case input.IssuedOn.After(today):
		return nil, tools.InvalidInput("issued_on can't be in the future.")
	case input.DueOn.Before(*input.IssuedOn):
		return nil, tools.InvalidInput("due_on can't be before issued_on.")
	case input.ClosedOn != nil && input.Status == Open:
		return nil, tools.InvalidInput("An open invoice has no closed_on.")
	case input.ClosedOn != nil && input.ClosedOn.After(today):
		return nil, tools.InvalidInput("closed_on can't be in the future.")
	case len(input.Lines) == 0:
		return nil, tools.InvalidInput("An invoice needs at least one line.")
	}
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}

	history := History{
		Draft:      Draft{ClientID: input.ClientID, IssuedOn: *input.IssuedOn, DueOn: *input.DueOn, Notes: input.Notes},
		Number:     number,
		Status:     input.Status,
		ClosedOn:   input.ClosedOn,
		VoidReason: input.VoidReason,
	}
	for _, line := range input.Lines {
		history.Lines = append(history.Lines, Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	invoice, err := Import(ctx, history)
	if errors.Is(err, ErrNumberTaken) {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "Invoice " + number + " is already on record."}
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"invoice": invoice}, nil
}
