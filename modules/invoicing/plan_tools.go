package invoicing

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/access"
	"tradehall/core/tools"
)

// planTools cover recurring invoices and taking back a quote.
func planTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "invoicing_list_recurring", Module: "invoicing", Title: "List recurring invoices",
			Description: "List recurring invoice plans with their lines, interval, and the date the next invoice " +
				"goes out. Stopped plans are left out unless include_stopped is true.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id":       map[string]any{"type": "integer"},
					"include_stopped": map[string]any{"type": "boolean", "default": false},
				},
			},
			Permission: viewInvoices, Effect: tools.Read, Run: listPlansTool,
		},
		{
			Name: "invoicing_create_recurring", Module: "invoicing", Title: "Schedule a recurring invoice",
			Description: "Schedule an invoice that's issued and emailed to the client every month, quarter, or " +
				"year, starting on starts_on (today sends the first one with the next daily run). Confirm the " +
				"lines, amounts, and start date with the user first.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id": map[string]any{"type": "integer"},
					"interval":  map[string]any{"type": "string", "enum": []string{"monthly", "quarterly", "yearly"}},
					"starts_on": map[string]any{"type": "string", "description": "YYYY-MM-DD, the first invoice's date."},
					"ends_on":   map[string]any{"type": "string", "description": "YYYY-MM-DD. Leave out to run until stopped."},
					"due_days":  map[string]any{"type": "integer", "minimum": 0, "maximum": 365, "description": "Defaults to 30."},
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
				"required": []string{"client_id", "interval", "starts_on", "lines"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: createPlanTool,
		},
		{
			Name: "invoicing_stop_recurring", Module: "invoicing", Title: "Stop a recurring invoice",
			Description: "Stop a recurring invoice plan. Invoices it already issued stay as they are.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"recurring_id": map[string]any{"type": "integer"}},
				"required":   []string{"recurring_id"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: stopPlanTool,
		},
		{
			Name: "invoicing_withdraw_quote", Module: "invoicing", Title: "Withdraw a quote",
			Description: "Take back a quote the client hasn't accepted or declined. They can no longer answer it.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"quote_id": map[string]any{"type": "integer"}},
				"required":   []string{"quote_id"},
			},
			Permission: manageInvoices, Effect: tools.Write, Run: withdrawQuoteTool,
		},
	}
}

type planFilter struct {
	ClientID       *int64 `json:"client_id"`
	IncludeStopped bool   `json:"include_stopped"`
}

func listPlansTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[planFilter](call)
	if err != nil {
		return nil, err
	}

	visible, err := access.Scope[RecurringInvoice](ctx, call.User, viewInvoices, access.ClientOwned)
	if err != nil {
		return nil, err
	}
	query := model.Query[RecurringInvoice]().Scope(visible).With("client", "lines").OrderBy("next_on")
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if !input.IncludeStopped {
		query = query.WhereEq("active", true)
	}
	plans, err := query.Limit(100).Get(ctx)
	if err != nil {
		return nil, err
	}

	listed := []map[string]any{}
	for _, plan := range plans {
		listed = append(listed, map[string]any{"plan": plan, "amount": planAmount(plan)})
	}

	return map[string]any{"recurring": listed}, nil
}

type toolPlan struct {
	ClientID int64      `json:"client_id"`
	Interval Interval   `json:"interval"`
	StartsOn date.Date  `json:"starts_on"`
	EndsOn   *date.Date `json:"ends_on"`
	DueDays  *int       `json:"due_days"`
	Notes    *string    `json:"notes"`
	Lines    []struct {
		Description string          `json:"description"`
		Quantity    numeric.Decimal `json:"quantity"`
		UnitPrice   numeric.Decimal `json:"unit_price"`
	} `json:"lines"`
}

func createPlanTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[toolPlan](call)
	if err != nil {
		return nil, err
	}

	switch {
	case input.Interval != Monthly && input.Interval != Quarterly && input.Interval != Yearly:
		return nil, tools.InvalidInput("interval must be monthly, quarterly, or yearly.")
	case input.StartsOn.IsZero():
		return nil, tools.InvalidInput("starts_on is required.")
	case input.StartsOn.Before(date.Today(ctx)):
		return nil, tools.InvalidInput("starts_on can't be in the past.")
	case input.EndsOn != nil && !input.EndsOn.After(input.StartsOn):
		return nil, tools.InvalidInput("ends_on must be after starts_on.")
	case len(input.Lines) == 0:
		return nil, tools.InvalidInput("A recurring invoice needs at least one line.")
	case input.DueDays != nil && (*input.DueDays < 0 || *input.DueDays > 365):
		return nil, tools.InvalidInput("due_days must be from 0 to 365.")
	}
	if err := toolClient(ctx, call.User, manageInvoices, input.ClientID); err != nil {
		return nil, err
	}

	plan := Plan{ClientID: input.ClientID, Interval: input.Interval, StartsOn: input.StartsOn, EndsOn: input.EndsOn, DueDays: 30, Notes: input.Notes}
	if input.DueDays != nil {
		plan.DueDays = *input.DueDays
	}
	for _, line := range input.Lines {
		if strings.TrimSpace(line.Description) == "" {
			return nil, tools.InvalidInput("Every line needs a description.")
		}
		plan.Lines = append(plan.Lines, PlanLine{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	recurring, err := StartPlan(ctx, plan)
	if err != nil {
		return nil, err
	}

	return map[string]any{"recurring": recurring}, nil
}

type planID struct {
	RecurringID int64 `json:"recurring_id"`
}

func stopPlanTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[planID](call)
	if err != nil {
		return nil, err
	}
	recurring, err := model.Find[RecurringInvoice](ctx, input.RecurringID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("recurring invoice")
	} else if err != nil {
		return nil, err
	}
	if err := toolClient(ctx, call.User, manageInvoices, recurring.ClientID); err != nil {
		return nil, tools.NotFound("recurring invoice")
	}
	if err := StopPlan(ctx, &recurring); err != nil {
		return nil, err
	}

	return map[string]any{"recurring": recurring}, nil
}

type quoteID struct {
	QuoteID int64 `json:"quote_id"`
}

func withdrawQuoteTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[quoteID](call)
	if err != nil {
		return nil, err
	}
	quote, err := model.Find[Quote](ctx, input.QuoteID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("quote")
	} else if err != nil {
		return nil, err
	}
	if allowed, err := access.Allows(ctx, call.User, manageInvoices, quoteRecord(quote)); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("quote")
	}
	if err := WithdrawQuote(ctx, &quote); errors.Is(err, ErrQuoteClosed) {
		return nil, tools.InvalidInput("Only a quote waiting on the client can be withdrawn.")
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"quote": quote}, nil
}
