package workspace

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	text := map[string]any{"type": "string"}
	day := map[string]any{"type": "string", "description": "A date such as 2027-06-30."}
	customer := map[string]any{
		"client_id":             id,
		"name":                  map[string]any{"type": "string", "description": "What staff call the account, usually the client's name."},
		"domain":                map[string]any{"type": "string", "description": "The account's primary domain, such as craftcoffee.com."},
		"admin_email":           map[string]any{"type": "string", "description": "A super admin of the account that the service account acts as when it syncs, such as admin@craftcoffee.com."},
		"notes":                 map[string]any{"type": "string", "description": "Staff-only notes. Never put passwords here."},
		"portal_visible":        map[string]any{"type": "boolean", "description": "Show the account's licenses in the client's portal. Defaults to true."},
		"seats_follow_assigned": map[string]any{"type": "boolean", "description": "Let each sync set subscription seats, and any agreement they bill, to the licenses assigned in Google, as a Flexible plan bills. Defaults to false."},
	}
	subscription := map[string]any{
		"product":      map[string]any{"type": "string", "description": "The license, such as Google Workspace Business Standard."},
		"sku":          map[string]any{"type": "string", "description": "Google's SKU ID, such as 1010020028 for Business Standard."},
		"seats":        map[string]any{"type": "integer", "minimum": 0, "description": "Seats paid for."},
		"assigned":     map[string]any{"type": "integer", "minimum": 0, "description": "Licenses given to users, if known."},
		"plan":         map[string]any{"type": "string", "enum": plans, "description": "flexible bills monthly for what's assigned; annual commits to seats until renews_on."},
		"renews_on":    day,
		"auto_renew":   map[string]any{"type": "boolean"},
		"cost":         map[string]any{"type": "string", "description": "What one seat costs the business a month, such as \"14.00\"."},
		"agreement_id": map[string]any{"type": "integer", "description": "The client's agreement whose count follows the seats."},
		"bills_as":     map[string]any{"type": "string", "enum": billsAs, "description": "users sets the agreement's user count; line sets the quantity of the add-on named in line; none bills nothing."},
		"line":         text,
	}
	billingNote := " When the subscription bills an agreement, the agreement's count changes to the seats from its next bill, which changes what the client pays, so confirm that with the user first."

	return []tools.Tool{
		{
			Name: "workspace_list", Module: "workspace", Title: "List Google Workspace accounts",
			Description: "Client Google Workspace accounts with their subscriptions, seat totals, unused seats, sync state, and " +
				"whether each subscription's seats match the agreement that bills them. Pass client_id for one client's.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "workspace_get", Module: "workspace", Title: "Get a Google Workspace account",
			Description: "One account with its admin, notes, and subscriptions (seats, assigned, plan, renewal, cost, and the agreement that bills them).",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"customer_id": id}, "required": []string{"customer_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "workspace_create", Module: "workspace", Title: "Add a Google Workspace account",
			Description: "Record a client's Google Workspace account. Its licenses show in the client's portal unless portal_visible is false, so confirm with the user before showing them.",
			Schema:      map[string]any{"type": "object", "properties": customer, "required": []string{"client_id", "name", "domain"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "workspace_update", Module: "workspace", Title: "Change a Google Workspace account",
			Description: "Change an account's details or admin, or move it to another client (which stops its subscriptions billing the old client's agreement). Send only the fields to change.",
			Schema:      map[string]any{"type": "object", "properties": with("customer_id", customer), "required": []string{"customer_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "workspace_add_subscription", Module: "workspace", Title: "Add a Google Workspace subscription",
			Description: "Add a license subscription to an account." + billingNote,
			Schema:      map[string]any{"type": "object", "properties": with("customer_id", subscription), "required": []string{"customer_id", "product", "seats"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: addSubscriptionTool,
		},
		{
			Name: "workspace_update_subscription", Module: "workspace", Title: "Change a Google Workspace subscription",
			Description: "Change a subscription's seats, assigned count, plan, renewal, cost, or the agreement that bills it. Send only the fields to change." + billingNote,
			Schema:      map[string]any{"type": "object", "properties": with("subscription_id", subscription), "required": []string{"subscription_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateSubscriptionTool,
		},
		{
			Name: "workspace_sync", Module: "workspace", Title: "Sync a Google Workspace account now",
			Description: "Read an account's users, licenses, and 2-Step Verification from Google now, instead of waiting for the nightly " +
				"sync. Needs the account's admin_email and domain-wide delegation in its Admin console. Fills licenses in use; with " +
				"seats_follow_assigned on, it also sets seats and any agreement they bill.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"customer_id": id}, "required": []string{"customer_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: syncTool,
		},
		{
			Name: "workspace_list_users", Module: "workspace", Title: "List a Google Workspace account's users",
			Description: "An account's users as the last sync read them: email, suspended or archived, admin, licenses, and whether " +
				"each has 2-Step Verification set up (enrolled_2sv) and required (enforced_2sv). Pass without_2sv to list only " +
				"licensed, active users who haven't set it up.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"customer_id": id, "without_2sv": map[string]any{"type": "boolean"},
			}, "required": []string{"customer_id"}},
			Permission: ViewPermission, Effect: tools.Read, Run: listUsersTool,
		},
	}
}

func syncTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[customerRequest](call)
	if err != nil {
		return nil, err
	}
	customer, err := toolCustomer(ctx, call.User, input.CustomerID, ManagePermission)
	if err != nil {
		return nil, err
	}
	synced, err := Sync(ctx, customer, call.User)
	if err != nil {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	}

	return map[string]any{"synced": synced}, nil
}

func listUsersTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		CustomerID int64 `json:"customer_id"`
		Without2SV bool  `json:"without_2sv"`
	}](call)
	if err != nil {
		return nil, err
	}
	customer, err := toolCustomer(ctx, call.User, input.CustomerID, ViewPermission)
	if err != nil {
		return nil, err
	}
	users, err := usersOf(ctx, customer)
	if err != nil {
		return nil, err
	}
	shown := []User{}
	for _, u := range users {
		if !input.Without2SV || (u.Licensed() && u.Active() && !u.Enrolled) {
			shown = append(shown, u)
		}
	}

	return map[string]any{"summary": userSummary(users), "users": shown, "synced_at": customer.SyncedAt, "sync_error": customer.SyncError}, nil
}

func with(key string, properties map[string]any) map[string]any {
	out := map[string]any{key: map[string]any{"type": "integer"}}
	for k, v := range properties {
		out[k] = v
	}

	return out
}

type listRequest struct {
	ClientID *int64 `json:"client_id"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listRequest](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Customer]().With("client").With("subscriptions").OrderBy("name")
	if call.User != nil {
		visible, err := visibleCustomers(ctx, call.User, ViewPermission)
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

	return map[string]any{"customers": summaries(ctx, found)}, nil
}

type customerRequest struct {
	CustomerID    int64   `json:"customer_id"`
	ClientID      *int64  `json:"client_id"`
	Name          *string `json:"name"`
	Domain        *string `json:"domain"`
	AdminEmail    *string `json:"admin_email"`
	Notes         *string `json:"notes"`
	PortalVisible *bool   `json:"portal_visible"`
	SeatsFollow   *bool   `json:"seats_follow_assigned"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[customerRequest](call)
	if err != nil {
		return nil, err
	}
	customer, err := toolCustomer(ctx, call.User, input.CustomerID, ViewPermission)
	if err != nil {
		return nil, err
	}

	return detail(ctx, customer), nil
}

func detail(ctx context.Context, customer Customer) map[string]any {
	row := summary(ctx, customer)
	row["notes"] = customer.Notes

	return map[string]any{"customer": row}
}

func detailsOf(customer Customer) Details {
	return Details{
		Name: customer.Name, Domain: customer.Domain, AdminEmail: customer.AdminEmail, Notes: customer.Notes,
		PortalVisible: customer.PortalVisible, SeatsFollowAssigned: customer.SeatsFollowAssigned,
	}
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

func checkDetails(details Details) error {
	switch {
	case details.Name == "" || len(details.Name) > 255:
		return tools.InvalidInput("name is required, 255 characters at most.")
	case details.Domain == "" || len(details.Domain) > 255:
		return tools.InvalidInput("domain is required, such as craftcoffee.com.")
	case details.AdminEmail != nil && *details.AdminEmail != "" && !strings.Contains(*details.AdminEmail, "@"):
		return tools.InvalidInput("admin_email must be an email address, such as admin@craftcoffee.com.")
	}

	return nil
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[customerRequest](call)
	if err != nil {
		return nil, err
	}
	if input.ClientID == nil {
		return nil, tools.InvalidInput("client_id is required.")
	}
	details := apply(input, Details{PortalVisible: true})
	if err := checkDetails(details); err != nil {
		return nil, err
	}
	if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
		return nil, err
	}
	customer, err := Add(ctx, *input.ClientID, details, call.User)
	if err != nil {
		return nil, err
	}

	return detail(ctx, customer), nil
}

func apply(in customerRequest, details Details) Details {
	if in.Name != nil {
		details.Name = *in.Name
	}
	if in.Domain != nil {
		details.Domain = *in.Domain
	}
	if in.AdminEmail != nil {
		details.AdminEmail = in.AdminEmail
	}
	if in.Notes != nil {
		details.Notes = in.Notes
	}
	if in.PortalVisible != nil {
		details.PortalVisible = *in.PortalVisible
	}
	if in.SeatsFollow != nil {
		details.SeatsFollowAssigned = *in.SeatsFollow
	}

	return details
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[customerRequest](call)
	if err != nil {
		return nil, err
	}
	customer, err := toolCustomer(ctx, call.User, input.CustomerID, ManagePermission)
	if err != nil {
		return nil, err
	}
	details := apply(input, detailsOf(customer))
	if err := checkDetails(details); err != nil {
		return nil, err
	}
	if input.ClientID != nil && *input.ClientID != customer.ClientID {
		if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
			return nil, err
		}
		if customer, err = MoveTo(ctx, customer, *input.ClientID); err != nil {
			return nil, err
		}
	}
	if customer, err = Change(ctx, customer, details); err != nil {
		return nil, err
	}

	return detail(ctx, customer), nil
}

type subscriptionRequest struct {
	CustomerID     int64            `json:"customer_id"`
	SubscriptionID int64            `json:"subscription_id"`
	Product        *string          `json:"product"`
	SKU            *string          `json:"sku"`
	Seats          *int             `json:"seats"`
	Assigned       *int             `json:"assigned"`
	Plan           *string          `json:"plan"`
	RenewsOn       *date.Date       `json:"renews_on"`
	AutoRenew      *bool            `json:"auto_renew"`
	Cost           *numeric.Decimal `json:"cost"`
	AgreementID    *int64           `json:"agreement_id"`
	BillsAs        *string          `json:"bills_as"`
	Line           *string          `json:"line"`
}

func (in subscriptionRequest) apply(terms Terms) Terms {
	if in.Product != nil {
		terms.Product = *in.Product
	}
	if in.SKU != nil {
		terms.SKU = in.SKU
	}
	if in.Seats != nil {
		terms.Seats = *in.Seats
	}
	if in.Assigned != nil {
		terms.Assigned = in.Assigned
	}
	if in.Plan != nil {
		terms.Plan = Plan(*in.Plan)
	}
	if in.RenewsOn != nil {
		terms.RenewsOn = in.RenewsOn
	}
	if in.AutoRenew != nil {
		terms.AutoRenew = *in.AutoRenew
	}
	if in.Cost != nil {
		terms.Cost = in.Cost
	}
	if in.AgreementID != nil {
		terms.AgreementID = in.AgreementID
	}
	if in.BillsAs != nil {
		terms.BillsAs = BillsAs(*in.BillsAs)
	}
	if in.Line != nil {
		terms.Line = in.Line
	}

	return terms
}

func termsOf(s Subscription) Terms {
	return Terms{
		Product: s.Product, SKU: s.SKU, Seats: s.Seats, Assigned: s.Assigned, Plan: s.Plan, RenewsOn: s.RenewsOn,
		AutoRenew: s.AutoRenew, Cost: s.Cost, AgreementID: s.AgreementID, BillsAs: s.BillsAs, Line: s.Line,
	}
}

func checkTerms(terms Terms) error {
	switch {
	case terms.Product == "" || len(terms.Product) > 255:
		return tools.InvalidInput("product is required, 255 characters at most.")
	case terms.Seats < 0:
		return tools.InvalidInput("seats can't be negative.")
	case !slices.Contains(plans, string(terms.Plan)):
		return tools.InvalidInput("plan must be flexible or annual.")
	case !slices.Contains(billsAs, string(terms.BillsAs)):
		return tools.InvalidInput("bills_as must be none, users, or line.")
	}

	return nil
}

func saveTool(ctx context.Context, call tools.Invocation, customer Customer, existing *Subscription, terms Terms) (any, error) {
	if err := checkTerms(terms); err != nil {
		return nil, err
	}
	var problem *BillingProblem
	if err := mayBill(ctx, call.User, customer, terms, existing); errors.As(err, &problem) {
		return nil, tools.InvalidInput(problem.Message)
	} else if err != nil {
		return nil, err
	}
	saved, err := SaveSubscription(ctx, customer, existing, terms, call.User)
	if err != nil {
		return nil, err
	}
	customer, err = findCustomer(ctx, customer.ID)
	if err != nil {
		return nil, err
	}
	result := detail(ctx, customer)
	result["subscription"], result["agreement_updated"] = subscriptionRow(ctx, saved.Subscription, true), saved.Billed

	return result, nil
}

func addSubscriptionTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[subscriptionRequest](call)
	if err != nil {
		return nil, err
	}
	customer, err := toolCustomer(ctx, call.User, input.CustomerID, ManagePermission)
	if err != nil {
		return nil, err
	}

	return saveTool(ctx, call, customer, nil, input.apply(Terms{Plan: Flexible, AutoRenew: true, BillsAs: NotBilled}))
}

func updateSubscriptionTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[subscriptionRequest](call)
	if err != nil {
		return nil, err
	}
	subscription, err := model.Find[Subscription](ctx, input.SubscriptionID)
	if err != nil {
		return nil, tools.NotFound("subscription")
	}
	customer, err := toolCustomer(ctx, call.User, subscription.CustomerID, ManagePermission)
	if err != nil {
		return nil, err
	}

	return saveTool(ctx, call, customer, &subscription, input.apply(termsOf(subscription)))
}
