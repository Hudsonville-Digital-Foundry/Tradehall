package agreements

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "agreements_list", Module: "agreements", Title: "List agreements",
			Description: "Client agreements that are active or starting soon, with each one's monthly amount " +
				"(plan plus add-ons, before covered hours) and this month's support hours against what it includes. " +
				"Pass client_id for one client's agreements, ended ones included.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id}},
			Permission: viewAgreements, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "agreements_get", Module: "agreements", Title: "Get an agreement",
			Description: "One agreement's terms, add-ons, this month's support hours, and the months it has billed.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"agreement_id": id}, "required": []string{"agreement_id"}},
			Permission:  viewAgreements, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "agreements_list_plans", Module: "agreements", Title: "List agreement plans",
			Description: "The monthly plans the business sells: pricing (flat, per_user, or per_device), price, and included hours.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{}},
			Permission:  viewAgreements, Effect: tools.Read, Run: plansTool,
		},
		{
			Name: "agreements_set_quantity", Module: "agreements", Title: "Change an agreement's user or device count",
			Description: "Set how many users or devices a per-user or per-device agreement covers. It applies from the next " +
				"month billed. Confirm the new count with the user first.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"agreement_id": id, "quantity": map[string]any{"type": "integer", "minimum": 1, "maximum": 10000}},
				"required":   []string{"agreement_id", "quantity"},
			},
			Permission: manageAgreements, Effect: tools.Write, Run: setQuantityTool,
		},
	}
}

type listRequest struct {
	ClientID *int64 `json:"client_id"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listRequest](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Agreement]().With("client").With("lines").OrderBy("id")
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	} else {
		query = query.WhereNotNull("next_bill_on")
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, len(found))
	for i, agreement := range found {
		if rows[i], err = summary(ctx, agreement); err != nil {
			return nil, err
		}
	}

	return map[string]any{"agreements": rows}, nil
}

type agreementRequest struct {
	AgreementID int64 `json:"agreement_id"`
	Quantity    int   `json:"quantity"`
}

func findAgreement(ctx context.Context, call tools.Invocation) (Agreement, agreementRequest, error) {
	input, err := tools.Input[agreementRequest](call)
	if err != nil {
		return Agreement{}, input, err
	}
	agreement, err := model.Query[Agreement]().With("client").With("lines").WhereEq("id", input.AgreementID).First(ctx)
	if db.IsNotFound(err) {
		return agreement, input, tools.NotFound("agreement")
	}

	return agreement, input, err
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	agreement, _, err := findAgreement(ctx, call)
	if err != nil {
		return nil, err
	}
	row, err := summary(ctx, agreement)
	if err != nil {
		return nil, err
	}
	bills, err := model.Query[Bill]().WhereEq("agreement_id", agreement.ID).OrderByDesc("period_start").Limit(12).Get(ctx)
	if err != nil {
		return nil, err
	}
	row["lines"], row["bills"], row["notes"] = agreement.Lines, bills, agreement.Notes

	return map[string]any{"agreement": row}, nil
}

func plansTool(ctx context.Context, _ tools.Invocation) (any, error) {
	plans, err := model.Query[Plan]().WhereEq("active", true).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"plans": plans}, nil
}

func setQuantityTool(ctx context.Context, call tools.Invocation) (any, error) {
	agreement, input, err := findAgreement(ctx, call)
	if err != nil {
		return nil, err
	}
	if agreement.Pricing == Flat {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "This agreement has a flat price, so it has no user or device count."}
	}
	if input.Quantity < 1 {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "quantity must be at least 1."}
	}
	terms := termsOf(agreement)
	terms.Quantity = input.Quantity
	if err := Change(ctx, &agreement, terms, call.User); errors.Is(err, ErrAlreadyBilled) {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	} else if err != nil {
		return nil, err
	}
	row, err := summary(ctx, agreement)

	return map[string]any{"agreement": row}, err
}

// summary is an agreement as the list, tools, and pages show it: its terms with this month's hours.
func summary(ctx context.Context, agreement Agreement) (map[string]any, error) {
	usage, err := CurrentUsage(ctx, agreement)
	if err != nil {
		return nil, err
	}
	row := payload(ctx, agreement)["agreement"].(map[string]any)
	row["plan_amount"], row["usage"] = agreement.PlanAmount(), usage
	if agreement.Client != nil {
		row["client"] = map[string]any{"id": agreement.Client.ID, "name": agreement.Client.Name}
	}

	return row, nil
}

func termsOf(agreement Agreement) Terms {
	terms := Terms{
		PlanID: agreement.PlanID, Name: agreement.Name, Pricing: agreement.Pricing, Price: agreement.Price,
		Quantity: agreement.Quantity, IncludedHours: agreement.IncludedHours, StartsOn: agreement.StartsOn,
		EndsOn: agreement.EndsOn, Notes: agreement.Notes,
	}
	for _, line := range agreement.Lines {
		terms.Lines = append(terms.Lines, LineTerms{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	return terms
}
