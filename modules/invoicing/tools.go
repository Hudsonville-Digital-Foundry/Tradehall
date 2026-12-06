package invoicing

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "invoicing_list_invoices", Module: "invoicing", Title: "List invoices",
			Description: "List invoices, newest first. Filter by client, or by status: open, paid, void, or overdue " +
				"(open and past its due date).",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id": map[string]any{"type": "integer"},
					"status":    map[string]any{"type": "string", "enum": []string{"open", "paid", "void", "overdue"}},
					"limit":     map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				},
			},
			Permission: viewInvoices, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "invoicing_get_invoice", Module: "invoicing", Title: "Get an invoice",
			Description: "One invoice with its line items, by ID or by number such as INV-00012.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"invoice_id": map[string]any{"type": "integer"},
					"number":     map[string]any{"type": "string"},
				},
			},
			Permission: viewInvoices, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "invoicing_summary", Module: "invoicing", Title: "Billing summary",
			Description: "What is owed in total, how much of it is overdue, and the monthly recurring revenue from " +
				"active plans.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: viewInvoices, Effect: tools.Read, Run: summaryTool,
		},
		{
			Name: "invoicing_create_invoice", Module: "invoicing", Title: "Issue an invoice",
			Description: "Issue an invoice to a client. Issuing emails it to the client right away, so confirm the " +
				"lines and amounts first. Amounts are in the account's currency, such as 45.00.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id": map[string]any{"type": "integer"},
					"due_on":    map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to 30 days from today."},
					"notes":     map[string]any{"type": "string"},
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
				"required": []string{"client_id", "lines"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: createTool,
		},
		importToolDefinition(),
		{
			Name: "invoicing_record_payment", Module: "invoicing", Title: "Record a payment",
			Description: "Mark an invoice paid in full, for a payment received outside Tradehall such as a check. " +
				"Emails the client a receipt.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"invoice_id": map[string]any{"type": "integer"}},
				"required":   []string{"invoice_id"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: recordPaymentTool,
		},
		{
			Name: "invoicing_void_invoice", Module: "invoicing", Title: "Void an invoice",
			Description: "Void an open invoice issued by mistake. The client sees it as void, any online payment " +
				"page closes, and work it billed goes back to unbilled. Paid invoices can't be voided.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"invoice_id": map[string]any{"type": "integer"},
					"reason":     map[string]any{"type": "string", "description": "Shown to the client."},
				},
				"required": []string{"invoice_id"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: voidTool,
		},
		{
			Name: "invoicing_list_quotes", Module: "invoicing", Title: "List quotes",
			Description: "List quotes, newest first, with their status: sent (waiting on the client), accepted, " +
				"declined, or withdrawn. A sent quote past expires_on can no longer be accepted.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"client_id": map[string]any{"type": "integer"}},
			},
			Permission: viewInvoices, Effect: tools.Read, Run: listQuotesTool,
		},
		{
			Name: "invoicing_send_quote", Module: "invoicing", Title: "Send a quote",
			Description: "Send a client a quote to accept or decline in their portal. It's emailed right away, so " +
				"confirm the lines and amounts first. Accepting it issues an invoice with the same lines, due " +
				"due_days later.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id":  map[string]any{"type": "integer"},
					"expires_on": map[string]any{"type": "string", "description": "YYYY-MM-DD. Defaults to 30 days from today."},
					"due_days":   map[string]any{"type": "integer", "minimum": 1, "maximum": 365, "description": "Defaults to 30."},
					"notes":      map[string]any{"type": "string"},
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
				"required": []string{"client_id", "lines"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: sendQuoteTool,
		},
	}
}

type filter struct {
	ClientID *int64  `json:"client_id"`
	Status   *string `json:"status"`
	Limit    *int    `json:"limit"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[filter](call)
	if err != nil {
		return nil, err
	}

	query := model.Query[Invoice]().With("client").OrderByDesc("issued_on").OrderByDesc("id")
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Status != nil {
		switch *input.Status {
		case "open":
			query = query.WhereEq("status", Open)
		case "paid":
			query = query.WhereEq("status", Paid)
		case "void":
			query = query.WhereEq("status", Void)
		case "overdue":
			query = query.WhereEq("status", Open).Where("due_on", "<", date.Of(date.Now(ctx)))
		default:
			return nil, tools.InvalidInput("Unknown status " + *input.Status + ".")
		}
	}

	limit := 25
	if input.Limit != nil {
		limit = max(1, min(*input.Limit, 100))
	}

	invoices, err := query.Limit(limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"invoices": invoices}, nil
}

type lookup struct {
	InvoiceID *int64  `json:"invoice_id"`
	Number    *string `json:"number"`
}

func find(ctx context.Context, input lookup) (Invoice, error) {
	var invoice Invoice
	var err error

	switch {
	case input.InvoiceID != nil:
		invoice, err = model.Find[Invoice](ctx, *input.InvoiceID)
	case input.Number != nil:
		invoice, err = model.Query[Invoice]().WhereEq("number", strings.ToUpper(strings.TrimSpace(*input.Number))).First(ctx)
	default:
		return invoice, tools.InvalidInput("Give an invoice_id or a number.")
	}

	if db.IsNotFound(err) {
		return invoice, tools.NotFound("invoice")
	}

	return invoice, err
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return nil, err
	}
	invoice, err := find(ctx, input)
	if err != nil {
		return nil, err
	}

	lines, err := model.Query[InvoiceLine]().WhereEq("invoice_id", invoice.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	client, err := model.Find[models.Client](ctx, invoice.ClientID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"invoice": invoice, "client": client, "lines": lines}, nil
}

func summaryTool(ctx context.Context, _ tools.Invocation) (any, error) {
	today := date.Of(date.Now(ctx))
	open, err := model.Query[Invoice]().WhereEq("status", Open).Get(ctx)
	if err != nil {
		return nil, err
	}
	monthly, err := MonthlyRevenue(ctx)
	if err != nil {
		return nil, err
	}

	outstanding, overdue := numeric.FromInt(0), numeric.FromInt(0)
	overdueCount := 0
	for _, invoice := range open {
		outstanding = outstanding.Add(invoice.Total)
		if invoice.DueOn.Before(today) {
			overdue = overdue.Add(invoice.Total)
			overdueCount++
		}
	}

	return map[string]any{
		"open_invoices":             len(open),
		"outstanding":               outstanding,
		"overdue_invoices":          overdueCount,
		"overdue":                   overdue,
		"monthly_recurring_revenue": monthly,
	}, nil
}

type toolInvoice struct {
	ClientID int64      `json:"client_id"`
	DueOn    *date.Date `json:"due_on"`
	Notes    *string    `json:"notes"`
	Lines    []struct {
		Description string          `json:"description"`
		Quantity    numeric.Decimal `json:"quantity"`
		UnitPrice   numeric.Decimal `json:"unit_price"`
	} `json:"lines"`
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[toolInvoice](call)
	if err != nil {
		return nil, err
	}

	if len(input.Lines) == 0 {
		return nil, tools.InvalidInput("An invoice needs at least one line.")
	}
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}

	today := date.Of(date.Now(ctx))
	dueOn := today.AddDays(30)
	if input.DueOn != nil {
		dueOn = *input.DueOn
	}
	if dueOn.Before(today) {
		return nil, tools.InvalidInput("due_on can't be in the past.")
	}

	draft := Draft{ClientID: input.ClientID, IssuedOn: today, DueOn: dueOn, Notes: input.Notes}
	for _, line := range input.Lines {
		draft.Lines = append(draft.Lines, Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	invoice, err := Issue(ctx, draft)
	if err != nil {
		return nil, err
	}

	return map[string]any{"invoice": invoice}, nil
}

func recordPaymentTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return nil, err
	}
	invoice, err := find(ctx, input)
	if err != nil {
		return nil, err
	}

	if !invoice.IsOpen() {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: invoice.Number + " is already " + string(invoice.Status) + "."}
	}
	if err := MarkPaid(ctx, &invoice); err != nil {
		return nil, err
	}

	return map[string]any{"invoice": invoice}, nil
}

type voidRequest struct {
	InvoiceID int64   `json:"invoice_id"`
	Reason    *string `json:"reason"`
}

func voidTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[voidRequest](call)
	if err != nil {
		return nil, err
	}
	invoice, err := find(ctx, lookup{InvoiceID: &input.InvoiceID})
	if err != nil {
		return nil, err
	}

	reason := ""
	if input.Reason != nil {
		reason = strings.TrimSpace(*input.Reason)
	}
	if err := VoidInvoice(ctx, &invoice, reason); errors.Is(err, ErrNotOpen) {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: invoice.Number + " is " + string(invoice.Status) + ", so it can't be voided."}
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"invoice": invoice}, nil
}

type quoteFilter struct {
	ClientID *int64 `json:"client_id"`
}

func listQuotesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[quoteFilter](call)
	if err != nil {
		return nil, err
	}

	query := model.Query[Quote]().With("client").OrderByDesc("id").Limit(50)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	quotes, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"quotes": quotes}, nil
}

type toolQuote struct {
	toolInvoice
	ExpiresOn *date.Date `json:"expires_on"`
	DueDays   *int       `json:"due_days"`
}

func sendQuoteTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[toolQuote](call)
	if err != nil {
		return nil, err
	}

	if len(input.Lines) == 0 {
		return nil, tools.InvalidInput("A quote needs at least one line.")
	}
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}

	today := date.Today(ctx)
	draft := QuoteDraft{ClientID: input.ClientID, IssuedOn: today, ExpiresOn: today.AddDays(30), DueDays: 30, Notes: input.Notes}
	if input.ExpiresOn != nil {
		if input.ExpiresOn.Before(today) {
			return nil, tools.InvalidInput("expires_on can't be in the past.")
		}
		draft.ExpiresOn = *input.ExpiresOn
	}
	if input.DueDays != nil {
		if *input.DueDays < 1 || *input.DueDays > 365 {
			return nil, tools.InvalidInput("due_days must be from 1 to 365.")
		}
		draft.DueDays = *input.DueDays
	}
	for _, line := range input.Lines {
		draft.Lines = append(draft.Lines, Line{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	quote, err := SendQuote(ctx, draft)
	if err != nil {
		return nil, err
	}

	return map[string]any{"quote": quote}, nil
}
