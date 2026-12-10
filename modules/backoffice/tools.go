package backoffice

import (
	"context"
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
	text := map[string]any{"type": "string"}
	account := map[string]any{
		"name":        map[string]any{"type": "string", "description": "The vendor, such as DigitalOcean or Cloudflare."},
		"url":         map[string]any{"type": "string", "description": "Where to sign in."},
		"login_email": map[string]any{"type": "string", "description": "The email or username the account signs in with."},
		"two_factor":  map[string]any{"type": "string", "description": "Where its second factor lives, such as 1Password or a YubiKey."},
		"paid_with":   map[string]any{"type": "string", "description": "How it's paid, such as Business card ending 4242."},
		"notes":       map[string]any{"type": "string", "description": "Never put passwords or recovery codes here."},
	}
	cost := map[string]any{
		"account_id":     map[string]any{"type": "integer", "description": "The vendor account it's billed under, from backoffice_list_accounts. 0 clears it."},
		"name":           map[string]any{"type": "string", "description": "What it is, such as Portal droplet or hudsonvilledigital.com."},
		"category":       map[string]any{"type": "string", "enum": categories},
		"amount":         map[string]any{"type": "string", "description": "What each charge costs, such as 18.00. A yearly cost gives the yearly amount."},
		"cadence":        map[string]any{"type": "string", "enum": cadences},
		"status":         map[string]any{"type": "string", "enum": statuses, "description": "running is paid now; proposed and planned are in the forecast; deferred and cut are kept for the record only."},
		"kind":           map[string]any{"type": "string", "enum": costKinds, "description": "overhead is the business's own; pass_through is paid for a client."},
		"client_id":      map[string]any{"type": "integer", "description": "The client a pass-through cost is for. 0 clears it."},
		"starts_on":      map[string]any{"type": "string", "description": "When it starts or started, such as 2027-01-01. Leave out for costs already running."},
		"next_charge_on": map[string]any{"type": "string", "description": "When it's next charged: the renewal date of a yearly cost, the date of a one-time cost."},
		"notes":          text,
	}

	return append([]tools.Tool{
		{
			Name: "backoffice_summary", Module: "backoffice", Title: "Business budget summary",
			Description: "The business's own monthly costs against its recurring revenue: run rate (Running costs, yearly ones spread over 12), " +
				"overhead and pass-through, committed (adds Proposed and Planned), monthly recurring revenue from recurring invoices and agreements, " +
				"net, progress to the revenue goal, totals by category, and charges in the next 60 days. When a bank is linked, bank holds the cash balance, " +
				"budget vs actual for the last 6 months (budgeted, spent on business charges, unbudgeted spending, charges waiting for review), and the Stripe balance and payouts. Set forecast_months (up to 36) " +
				"for a cash-basis forecast where yearly costs land in their renewal month.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"forecast_months": map[string]any{"type": "integer", "minimum": 0, "maximum": 36}}},
			Permission: ViewPermission, Effect: tools.Read, Run: summaryTool,
		},
		{
			Name: "backoffice_list_costs", Module: "backoffice", Title: "List business costs",
			Description: "What the business itself pays for, with account, category, amount, cadence, status, and next charge. Filter by status, " +
				"category, account_id, kind, or due_within_days for yearly and one-time charges coming up.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"status": cost["status"], "category": cost["category"], "account_id": id, "kind": cost["kind"],
				"due_within_days": map[string]any{"type": "integer", "minimum": 0},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listCostsTool,
		},
		{
			Name: "backoffice_get_cost", Module: "backoffice", Title: "Get a business cost",
			Description: "One of the business's costs with its notes.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"cost_id": id}, "required": []string{"cost_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getCostTool,
		},
		{
			Name: "backoffice_create_cost", Module: "backoffice", Title: "Add a business cost",
			Description: "Record something the business pays for. Defaults: category other, cadence monthly, status running, kind overhead.",
			Schema:      map[string]any{"type": "object", "properties": cost, "required": []string{"name", "amount"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createCostTool,
		},
		{
			Name: "backoffice_update_cost", Module: "backoffice", Title: "Change a business cost",
			Description: "Change a cost's details, such as its amount or renewal date, or set status to cut when it's cancelled. Send only the fields to change.",
			Schema:      map[string]any{"type": "object", "properties": with("cost_id", cost), "required": []string{"cost_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateCostTool,
		},
		{
			Name: "backoffice_import_costs", Module: "backoffice", Title: "Import business costs from CSV",
			Description: "Import costs from CSV text whose first row names the columns: Name and Amount (required), Account, Category, Cadence " +
				"(monthly, yearly, one-time), Status, Type (overhead or pass-through), Client, Starts, Next charge, Notes. A row whose account and name " +
				"match a cost already kept updates it; accounts are matched by name and added when new. When any row is wrong, nothing is saved and every problem is returned.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"csv": text}, "required": []string{"csv"}},
			Permission: ManagePermission, Effect: tools.Write, Run: importTool,
		},
		{
			Name: "backoffice_list_accounts", Module: "backoffice", Title: "List business accounts",
			Description: "The vendors the business has accounts with: where to sign in, the login, where 2FA lives, how it's paid, and what its Running costs come to a month. Never holds passwords.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{}},
			Permission:  ViewPermission, Effect: tools.Read, Run: listAccountsTool,
		},
		{
			Name: "backoffice_get_account", Module: "backoffice", Title: "Get a business account",
			Description: "One vendor account with its notes and costs.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"account_id": id}, "required": []string{"account_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getAccountTool,
		},
		{
			Name: "backoffice_create_account", Module: "backoffice", Title: "Add a business account",
			Description: "Record a vendor the business has an account with. Never pass passwords or recovery codes.",
			Schema:      map[string]any{"type": "object", "properties": account, "required": []string{"name"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createAccountTool,
		},
		{
			Name: "backoffice_update_account", Module: "backoffice", Title: "Change a business account",
			Description: "Change a vendor account's details. Send only the fields to change.",
			Schema:      map[string]any{"type": "object", "properties": with("account_id", account), "required": []string{"account_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateAccountTool,
		},
	}, bankTools()...)
}

func with(key string, properties map[string]any) map[string]any {
	out := map[string]any{key: map[string]any{"type": "integer"}}
	for k, v := range properties {
		out[k] = v
	}

	return out
}

func summaryTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		ForecastMonths int `json:"forecast_months"`
	}](call)
	if err != nil {
		return nil, err
	}
	summary, err := Summarize(ctx, call.User)
	if err != nil {
		return nil, err
	}
	coming, err := upcoming(ctx, 60)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"summary": summary, "upcoming_charges": costRows(ctx, coming)}
	bank, err := SummarizeBank(ctx)
	if err != nil {
		return nil, err
	}
	out["bank"] = bank
	if months := min(max(input.ForecastMonths, 0), 36); months > 0 {
		costs, err := model.Query[Cost]().Get(ctx)
		if err != nil {
			return nil, err
		}
		out["forecast"] = Forecast(ctx, costs, summary.Revenue, months)
	}

	return out, nil
}

type costRequest struct {
	CostID       int64            `json:"cost_id"`
	AccountID    *int64           `json:"account_id"`
	Name         *string          `json:"name"`
	Category     *string          `json:"category"`
	Amount       *numeric.Decimal `json:"amount"`
	Cadence      *string          `json:"cadence"`
	Status       *string          `json:"status"`
	Kind         *string          `json:"kind"`
	ClientID     *int64           `json:"client_id"`
	StartsOn     *date.Date       `json:"starts_on"`
	NextChargeOn *date.Date       `json:"next_charge_on"`
	Notes        *string          `json:"notes"`
}

func listCostsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		Status        *string `json:"status"`
		Category      *string `json:"category"`
		AccountID     *int64  `json:"account_id"`
		Kind          *string `json:"kind"`
		DueWithinDays *int    `json:"due_within_days"`
	}](call)
	if err != nil {
		return nil, err
	}
	var found []Cost
	if input.DueWithinDays != nil {
		found, err = upcoming(ctx, max(*input.DueWithinDays, 0))
	} else {
		found, err = model.Query[Cost]().With("account").With("client").OrderBy("name").Limit(1000).Get(ctx)
	}
	if err != nil {
		return nil, err
	}
	found = slices.DeleteFunc(found, func(c Cost) bool {
		return (input.Status != nil && string(c.Status) != *input.Status) ||
			(input.Category != nil && c.Category != *input.Category) ||
			(input.Kind != nil && string(c.Kind) != *input.Kind) ||
			(input.AccountID != nil && (c.AccountID == nil || *c.AccountID != *input.AccountID))
	})

	return map[string]any{"costs": costRows(ctx, found)}, nil
}

func toolCost(ctx context.Context, id int64) (Cost, error) {
	cost, err := findCost(ctx, id)
	if db.IsNotFound(err) {
		return cost, tools.NotFound("cost")
	}

	return cost, err
}

func getCostTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[costRequest](call)
	if err != nil {
		return nil, err
	}
	cost, err := toolCost(ctx, input.CostID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"cost": costRow(ctx, cost)}, nil
}

func applyCost(in costRequest, details CostDetails) (CostDetails, error) {
	if in.AccountID != nil {
		details.AccountID = in.AccountID
	}
	if in.Name != nil {
		details.Name = *in.Name
	}
	if in.Category != nil {
		details.Category = *in.Category
	}
	if in.Amount != nil {
		if in.Amount.Sign() < 0 {
			return details, tools.InvalidInput("amount can't be negative.")
		}
		details.Amount = in.Amount.Round(2)
	}
	if in.Cadence != nil {
		details.Cadence = Cadence(*in.Cadence)
	}
	if in.Status != nil {
		details.Status = Status(*in.Status)
	}
	if in.Kind != nil {
		details.Kind = Kind(*in.Kind)
	}
	if in.ClientID != nil {
		details.ClientID = in.ClientID
	}
	if in.StartsOn != nil {
		details.StartsOn = in.StartsOn
	}
	if in.NextChargeOn != nil {
		details.NextChargeOn = in.NextChargeOn
	}
	if in.Notes != nil {
		details.Notes = in.Notes
	}

	return details, checkCost(details)
}

func checkCost(d CostDetails) error {
	switch {
	case strings.TrimSpace(d.Name) == "" || len(d.Name) > 255:
		return tools.InvalidInput("name is required, 255 characters at most.")
	case !slices.Contains(categories, d.Category):
		return tools.InvalidInput("category must be one of " + strings.Join(categories, ", ") + ".")
	case !slices.Contains(cadences, string(d.Cadence)):
		return tools.InvalidInput("cadence must be monthly, yearly, or one_time.")
	case !slices.Contains(statuses, string(d.Status)):
		return tools.InvalidInput("status must be one of " + strings.Join(statuses, ", ") + ".")
	case !slices.Contains(costKinds, string(d.Kind)):
		return tools.InvalidInput("kind must be overhead or pass_through.")
	}

	return nil
}

// checkLinks makes sure the account and client a cost names exist.
func checkLinks(ctx context.Context, d CostDetails) error {
	if d.AccountID != nil && *d.AccountID != 0 {
		if _, err := model.Find[Account](ctx, *d.AccountID); err != nil {
			return tools.NotFound("account")
		}
	}
	if d.ClientID != nil && *d.ClientID != 0 {
		if _, err := model.Find[models.Client](ctx, *d.ClientID); err != nil {
			return tools.NotFound("client")
		}
	}

	return nil
}

func createCostTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[costRequest](call)
	if err != nil {
		return nil, err
	}
	if input.Amount == nil {
		return nil, tools.InvalidInput("amount is required.")
	}
	details, err := applyCost(input, CostDetails{Category: "other", Cadence: Monthly, Status: Running, Kind: Overhead, Amount: numeric.FromInt(0)})
	if err != nil {
		return nil, err
	}
	if err := checkLinks(ctx, details); err != nil {
		return nil, err
	}
	cost, err := AddCost(ctx, details)
	if err != nil {
		return nil, err
	}

	return map[string]any{"cost": costRow(ctx, cost)}, nil
}

func updateCostTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[costRequest](call)
	if err != nil {
		return nil, err
	}
	cost, err := toolCost(ctx, input.CostID)
	if err != nil {
		return nil, err
	}
	details, err := applyCost(input, costDetailsOf(cost))
	if err != nil {
		return nil, err
	}
	if err := checkLinks(ctx, details); err != nil {
		return nil, err
	}
	if cost, err = ChangeCost(ctx, cost, details); err != nil {
		return nil, err
	}

	return map[string]any{"cost": costRow(ctx, cost)}, nil
}

func importTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		CSV string `json:"csv"`
	}](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.CSV) == "" {
		return nil, tools.InvalidInput("csv is required.")
	}

	return Import(ctx, input.CSV)
}

type accountRequest struct {
	AccountID  int64   `json:"account_id"`
	Name       *string `json:"name"`
	URL        *string `json:"url"`
	LoginEmail *string `json:"login_email"`
	TwoFactor  *string `json:"two_factor"`
	PaidWith   *string `json:"paid_with"`
	Notes      *string `json:"notes"`
}

func listAccountsTool(ctx context.Context, _ tools.Invocation) (any, error) {
	accounts, err := model.Query[Account]().With("costs").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, len(accounts))
	for i, account := range accounts {
		rows[i] = accountRow(account)
	}

	return map[string]any{"accounts": rows}, nil
}

func toolAccount(ctx context.Context, id int64) (Account, error) {
	account, err := findAccount(ctx, id)
	if db.IsNotFound(err) {
		return account, tools.NotFound("account")
	}

	return account, err
}

func accountDetail(ctx context.Context, account Account) (map[string]any, error) {
	costs, err := model.Query[Cost]().With("account").With("client").WhereEq("account_id", account.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	account.Costs = costs
	out := accountRow(account)
	out["notes"], out["costs"] = account.Notes, costRows(ctx, costs)

	return map[string]any{"account": out}, nil
}

func getAccountTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	account, err := toolAccount(ctx, input.AccountID)
	if err != nil {
		return nil, err
	}

	return accountDetail(ctx, account)
}

func applyAccount(in accountRequest, details AccountDetails) (AccountDetails, error) {
	if in.Name != nil {
		details.Name = *in.Name
	}
	for _, pair := range [][2]**string{
		{&details.URL, &in.URL}, {&details.LoginEmail, &in.LoginEmail}, {&details.TwoFactor, &in.TwoFactor},
		{&details.PaidWith, &in.PaidWith}, {&details.Notes, &in.Notes},
	} {
		if *pair[1] != nil {
			*pair[0] = *pair[1]
		}
	}
	if strings.TrimSpace(details.Name) == "" || len(details.Name) > 255 {
		return details, tools.InvalidInput("name is required, 255 characters at most.")
	}

	return details, nil
}

func createAccountTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	details, err := applyAccount(input, AccountDetails{})
	if err != nil {
		return nil, err
	}
	account, err := AddAccount(ctx, details)
	if err != nil {
		return nil, err
	}

	return accountDetail(ctx, account)
}

func updateAccountTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	account, err := toolAccount(ctx, input.AccountID)
	if err != nil {
		return nil, err
	}
	details, err := applyAccount(input, accountDetailsOf(account))
	if err != nil {
		return nil, err
	}
	if account, err = ChangeAccount(ctx, account, details); err != nil {
		return nil, err
	}

	return accountDetail(ctx, account)
}
