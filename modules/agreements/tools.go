package agreements

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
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
		{
			Name: "agreements_create", Module: "agreements", Title: "Start an agreement",
			Description: "Put a client on a monthly agreement, usually from a plan (agreements_list_plans), which " +
				"fills in name, pricing, price, and included hours unless you send them. Each month is invoiced " +
				"and emailed to the client from starts_on, the first on that day, so confirm the terms with the " +
				"user first. add_ons are extra monthly lines.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id":      id,
					"plan_id":        id,
					"name":           map[string]any{"type": "string"},
					"pricing":        map[string]any{"type": "string", "enum": []string{"flat", "per_user", "per_device"}},
					"price":          map[string]any{"type": []string{"number", "string"}, "description": "Monthly price, per user or device unless flat."},
					"quantity":       map[string]any{"type": "integer", "minimum": 1, "maximum": 10000, "description": "Users or devices covered. Defaults to 1."},
					"included_hours": map[string]any{"type": []string{"number", "string"}},
					"starts_on":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"ends_on":        map[string]any{"type": "string", "description": "YYYY-MM-DD. Leave out to run until ended."},
					"notes":          map[string]any{"type": "string"},
					"add_ons": map[string]any{
						"type": "array",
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
				"required": []string{"client_id", "starts_on"},
			},
			Permission: manageAgreements, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "agreements_end", Module: "agreements", Title: "End an agreement",
			Description: "Set the last day an agreement covers. Months that started on or before it bill as usual; " +
				"nothing bills after it. Confirm the date with the user first.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"agreement_id": id, "ends_on": map[string]any{"type": "string", "description": "YYYY-MM-DD"}},
				"required":   []string{"agreement_id", "ends_on"},
			},
			Permission: manageAgreements, Effect: tools.Write, Run: endTool,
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
	visible, err := visibleAgreements(ctx, call.User, viewAgreements)
	if err != nil {
		return nil, err
	}
	query := model.Query[Agreement]().Scope(visible).With("client").With("lines").OrderBy("id")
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

func findAgreement(ctx context.Context, call tools.Invocation, permission string) (Agreement, agreementRequest, error) {
	input, err := tools.Input[agreementRequest](call)
	if err != nil {
		return Agreement{}, input, err
	}
	agreement, err := toolAgreement(ctx, call.User, input.AgreementID, permission)

	return agreement, input, err
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	agreement, _, err := findAgreement(ctx, call, viewAgreements)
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
	agreement, input, err := findAgreement(ctx, call, manageAgreements)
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

type newAgreement struct {
	ClientID      int64            `json:"client_id"`
	PlanID        *int64           `json:"plan_id"`
	Name          *string          `json:"name"`
	Pricing       *Pricing         `json:"pricing"`
	Price         *numeric.Decimal `json:"price"`
	Quantity      *int             `json:"quantity"`
	IncludedHours *numeric.Decimal `json:"included_hours"`
	StartsOn      date.Date        `json:"starts_on"`
	EndsOn        *date.Date       `json:"ends_on"`
	Notes         *string          `json:"notes"`
	AddOns        []struct {
		Description string          `json:"description"`
		Quantity    numeric.Decimal `json:"quantity"`
		UnitPrice   numeric.Decimal `json:"unit_price"`
	} `json:"add_ons"`
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newAgreement](call)
	if err != nil {
		return nil, err
	}
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if call.User != nil {
		if allowed, err := mayWriteFor(ctx, call.User, input.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.NotFound("client")
		}
	}

	terms := Terms{Pricing: Flat, Quantity: 1, StartsOn: input.StartsOn, EndsOn: input.EndsOn, Notes: input.Notes}
	if input.PlanID != nil {
		plan, err := model.Find[Plan](ctx, *input.PlanID)
		if db.IsNotFound(err) {
			return nil, tools.NotFound("plan")
		} else if err != nil {
			return nil, err
		}
		terms.PlanID, terms.Name, terms.Pricing, terms.Price, terms.IncludedHours = &plan.ID, plan.Name, plan.Pricing, plan.Price, plan.IncludedHours
	}
	if input.Name != nil {
		terms.Name = strings.TrimSpace(*input.Name)
	}
	if input.Pricing != nil {
		terms.Pricing = *input.Pricing
	}
	if input.Price != nil {
		terms.Price = input.Price.Round(2)
	}
	if input.Quantity != nil {
		terms.Quantity = *input.Quantity
	}
	if input.IncludedHours != nil {
		terms.IncludedHours = input.IncludedHours.Round(2)
	}
	for _, line := range input.AddOns {
		if strings.TrimSpace(line.Description) == "" {
			return nil, tools.InvalidInput("Every add-on needs a description.")
		}
		terms.Lines = append(terms.Lines, LineTerms{Description: line.Description, Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}

	switch {
	case terms.Name == "":
		return nil, tools.InvalidInput("Give a plan_id or a name.")
	case !slices.Contains(pricings, terms.Pricing):
		return nil, tools.InvalidInput("pricing must be flat, per_user, or per_device.")
	case terms.Price.Sign() < 0 || terms.IncludedHours.Sign() < 0:
		return nil, tools.InvalidInput("price and included_hours can't be negative.")
	case terms.Quantity < 1 || terms.Quantity > 10_000:
		return nil, tools.InvalidInput("quantity must be from 1 to 10000.")
	case input.StartsOn.IsZero():
		return nil, tools.InvalidInput("starts_on is required.")
	case input.EndsOn != nil && input.EndsOn.Before(input.StartsOn):
		return nil, tools.InvalidInput("ends_on can't be before starts_on.")
	}

	agreement, err := Start(ctx, input.ClientID, terms, call.User)
	if err != nil {
		return nil, err
	}
	row, err := summary(ctx, agreement)

	return map[string]any{"agreement": row}, err
}

type ending struct {
	EndsOn date.Date `json:"ends_on"`
}

func endTool(ctx context.Context, call tools.Invocation) (any, error) {
	agreement, _, err := findAgreement(ctx, call, manageAgreements)
	if err != nil {
		return nil, err
	}
	input, err := tools.Input[ending](call)
	if err != nil {
		return nil, err
	}
	if input.EndsOn.IsZero() {
		return nil, tools.InvalidInput("ends_on is required.")
	}
	if input.EndsOn.Before(agreement.StartsOn) {
		return nil, tools.InvalidInput("ends_on can't be before the agreement starts.")
	}
	if err := End(ctx, &agreement, input.EndsOn, call.User); err != nil {
		return nil, err
	}
	row, err := summary(ctx, agreement)

	return map[string]any{"agreement": row}, err
}
