package onepassword

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	account := map[string]any{
		"client_id":           id,
		"name":                map[string]any{"type": "string", "description": "What staff call the account, usually the client's name."},
		"sign_in_address":     map[string]any{"type": "string", "description": "Where the client's people sign in, such as creekside.1password.com."},
		"region":              map[string]any{"type": "string", "enum": regionNames, "description": "com for 1password.com (the default), ca, eu, or ent for ent.1password.com."},
		"plan":                map[string]any{"type": "string", "enum": plans, "description": "Only business and enterprise can sync; teams has no Users API."},
		"account_uuid":        map[string]any{"type": "string", "description": "1Password's 26-character account ID, from the URL after signing in to the account in a browser."},
		"oauth_client_id":     map[string]any{"type": "string", "description": "The client ID of the OAuth application (client credentials, View users scope) made in the client's account. Its client secret is pasted on the account's page; tools never take or show it."},
		"seats":               map[string]any{"type": "integer", "minimum": 0, "description": "Seats the business pays 1Password for."},
		"billing":             map[string]any{"type": "string", "enum": cycles, "description": "How often 1Password bills the account."},
		"renews_on":           map[string]any{"type": "string", "description": "A date such as 2027-06-30, for an annual plan."},
		"cost":                map[string]any{"type": "string", "description": "What one seat costs the business a month, such as \"7.99\"."},
		"agreement_id":        map[string]any{"type": "integer", "description": "The client's agreement whose count follows the seats."},
		"bills_as":            map[string]any{"type": "string", "enum": billsAs, "description": "users sets the agreement's user count; line sets the quantity of the add-on named in line; none bills nothing."},
		"line":                map[string]any{"type": "string", "description": "The agreement add-on that bills the seats, when bills_as is line."},
		"seats_follow_active": map[string]any{"type": "boolean", "description": "Let each sync set seats, and any agreement they bill, to the account's active users. Defaults to false."},
		"notes":               map[string]any{"type": "string", "description": "Staff-only notes. Never put passwords or secrets here."},
	}
	billingNote := " When the seats bill an agreement, the agreement's count changes to the seats from its next bill, which changes what the client pays, so confirm that with the user first."

	return []tools.Tool{
		{
			Name: "onepassword_list", Module: "onepassword", Title: "List 1Password accounts",
			Description: "Client 1Password accounts with their plan, seats paid for, active and suspended users from the last sync, " +
				"unused seats, monthly cost, and whether the seats match the agreement that bills them. Pass client_id for one client's.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "onepassword_get", Module: "onepassword", Title: "Get a 1Password account",
			Description: "One account with its connection details (never the client secret), seats, billing, sync state, and notes.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"account_id": id}, "required": []string{"account_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "onepassword_create", Module: "onepassword", Title: "Add a 1Password account",
			Description: "Record a client's 1Password account and the seats paid for." + billingNote,
			Schema:      map[string]any{"type": "object", "properties": account, "required": []string{"client_id", "name", "plan"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "onepassword_update", Module: "onepassword", Title: "Change a 1Password account",
			Description: "Change an account's details, seats, cost, or the agreement that bills it, or move it to another client " +
				"(which stops it billing the old client's agreement). Send only the fields to change." + billingNote,
			Schema:     map[string]any{"type": "object", "properties": with("account_id", account), "required": []string{"account_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "onepassword_sync", Module: "onepassword", Title: "Sync a 1Password account now",
			Description: "Read who has access to an account from the 1Password Users API now, read-only, instead of waiting for " +
				"the morning sync. Needs the account ID, OAuth client ID, and client secret. Fills active and suspended users; " +
				"with seats_follow_active on, it also sets seats and any agreement they bill.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"account_id": id}, "required": []string{"account_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: syncTool,
		},
		{
			Name: "onepassword_list_users", Module: "onepassword", Title: "List a 1Password account's users",
			Description: "An account's users as the last sync read them: name, email, suspended, and when they joined. People who " +
				"haven't accepted their invitation yet aren't listed. Pass suspended true or false to filter.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"account_id": id, "suspended": map[string]any{"type": "boolean"},
			}, "required": []string{"account_id"}},
			Permission: ViewPermission, Effect: tools.Read, Run: listUsersTool,
		},
	}
}

func with(key string, properties map[string]any) map[string]any {
	out := map[string]any{key: map[string]any{"type": "integer"}}
	for k, v := range properties {
		out[k] = v
	}

	return out
}

type accountRequest struct {
	AccountID         int64            `json:"account_id"`
	ClientID          *int64           `json:"client_id"`
	Name              *string          `json:"name"`
	SignInAddress     *string          `json:"sign_in_address"`
	Region            *string          `json:"region"`
	Plan              *string          `json:"plan"`
	AccountUUID       *string          `json:"account_uuid"`
	OAuthClientID     *string          `json:"oauth_client_id"`
	Seats             *int             `json:"seats"`
	Billing           *string          `json:"billing"`
	RenewsOn          *date.Date       `json:"renews_on"`
	Cost              *numeric.Decimal `json:"cost"`
	AgreementID       *int64           `json:"agreement_id"`
	BillsAs           *string          `json:"bills_as"`
	Line              *string          `json:"line"`
	SeatsFollowActive *bool            `json:"seats_follow_active"`
	Notes             *string          `json:"notes"`
}

func (in accountRequest) apply(d Details) Details {
	set := func(dst **string, src *string) {
		if src != nil {
			*dst = src
		}
	}
	if in.Name != nil {
		d.Name = *in.Name
	}
	set(&d.SignInAddress, in.SignInAddress)
	set(&d.AccountUUID, in.AccountUUID)
	set(&d.OAuthClientID, in.OAuthClientID)
	set(&d.Line, in.Line)
	set(&d.Notes, in.Notes)
	if in.Region != nil {
		d.Region = Region(*in.Region)
	}
	if in.Plan != nil {
		d.Plan = Plan(*in.Plan)
	}
	if in.Seats != nil {
		d.Seats = *in.Seats
	}
	if in.Billing != nil {
		d.Billing = Cycle(*in.Billing)
	}
	if in.RenewsOn != nil {
		d.RenewsOn = in.RenewsOn
	}
	if in.Cost != nil {
		d.Cost = in.Cost
	}
	if in.AgreementID != nil {
		d.AgreementID = in.AgreementID
	}
	if in.BillsAs != nil {
		d.BillsAs = BillsAs(*in.BillsAs)
	}
	if in.SeatsFollowActive != nil {
		d.SeatsFollowActive = *in.SeatsFollowActive
	}

	return d
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		ClientID *int64 `json:"client_id"`
	}](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Account]().With("client").OrderBy("name")
	if call.User != nil {
		visible, err := visibleAccounts(ctx, call.User, ViewPermission)
		if err != nil {
			return nil, err
		}
		query = query.Scope(visible)
	}
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"accounts": summaries(ctx, found)}, nil
}

func detail(ctx context.Context, account Account) map[string]any {
	row := summary(ctx, account)
	row["notes"] = account.Notes

	return map[string]any{"account": row}
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	account, err := toolAccount(ctx, call.User, input.AccountID, ViewPermission)
	if err != nil {
		return nil, err
	}

	return detail(ctx, account), nil
}

func clientFor(ctx context.Context, user *models.User, clientID int64) error {
	if _, err := model.Find[models.Client](ctx, clientID); err != nil {
		return tools.NotFound("client")
	}
	if user == nil {
		return nil
	}
	if allowed, err := access.MayUseForClient(ctx, user, ManagePermission, clientID); err != nil {
		return err
	} else if !allowed {
		return tools.NotFound("client")
	}

	return nil
}

// toolProblem turns a detail that can't be saved into the tool's input error.
func toolProblem(err error) error {
	var problem *Problem
	if errors.As(err, &problem) {
		return tools.InvalidInput(problem.Field + ": " + problem.Message)
	}

	return err
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	if input.ClientID == nil {
		return nil, tools.InvalidInput("client_id is required.")
	}
	if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
		return nil, err
	}
	details := input.apply(Details{Region: "com", Plan: Business, Billing: "monthly", BillsAs: NotBilled})
	if err := mayBill(ctx, call.User, *input.ClientID, details, nil); err != nil {
		return nil, toolProblem(err)
	}
	saved, err := Add(ctx, *input.ClientID, details, call.User)
	if err != nil {
		return nil, toolProblem(err)
	}
	result := detail(ctx, saved.Account)
	result["agreement_updated"] = saved.Billed

	return result, nil
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	account, err := toolAccount(ctx, call.User, input.AccountID, ManagePermission)
	if err != nil {
		return nil, err
	}
	clientID := account.ClientID
	details := detailsOf(account)
	if input.ClientID != nil && *input.ClientID != account.ClientID {
		if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
			return nil, err
		}
		clientID = *input.ClientID
		details.AgreementID, details.BillsAs, details.Line = nil, NotBilled, nil
	}
	details = input.apply(details)
	if err := mayBill(ctx, call.User, clientID, details, &account); err != nil {
		return nil, toolProblem(err)
	}
	if clientID != account.ClientID {
		if account, err = MoveTo(ctx, account, clientID); err != nil {
			return nil, err
		}
	}
	saved, err := Change(ctx, account, details, call.User)
	if err != nil {
		return nil, toolProblem(err)
	}
	result := detail(ctx, saved.Account)
	result["agreement_updated"] = saved.Billed

	return result, nil
}

func syncTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[accountRequest](call)
	if err != nil {
		return nil, err
	}
	account, err := toolAccount(ctx, call.User, input.AccountID, ManagePermission)
	if err != nil {
		return nil, err
	}
	synced, err := Sync(ctx, account, call.User)
	if err != nil {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	}

	return map[string]any{"synced": synced}, nil
}

func listUsersTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		AccountID int64 `json:"account_id"`
		Suspended *bool `json:"suspended"`
	}](call)
	if err != nil {
		return nil, err
	}
	account, err := toolAccount(ctx, call.User, input.AccountID, ViewPermission)
	if err != nil {
		return nil, err
	}
	users, err := usersOf(ctx, account)
	if err != nil {
		return nil, err
	}
	shown := []User{}
	for _, u := range users {
		if input.Suspended == nil || u.Suspended == *input.Suspended {
			shown = append(shown, u)
		}
	}

	return map[string]any{
		"users": shown, "active_users": account.ActiveUsers, "suspended_users": account.SuspendedUsers,
		"synced_at": account.SyncedAt, "sync_error": account.SyncError,
	}, nil
}
