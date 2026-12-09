package m365

import (
	"context"
	"errors"
	"slices"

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
	tenant := map[string]any{
		"client_id":              id,
		"name":                   map[string]any{"type": "string", "description": "What staff call the tenant, usually the client's name."},
		"domain":                 map[string]any{"type": "string", "description": "The tenant's default domain, such as contoso.onmicrosoft.com."},
		"directory_id":           map[string]any{"type": "string", "description": "The tenant's directory ID, a GUID from Entra, if known."},
		"admin_access":           map[string]any{"type": "string", "enum": adminAccesses, "description": "How staff reach the tenant: a GDAP relationship, an admin account the client gave, or none."},
		"gdap_expires_on":        day,
		"notes":                  map[string]any{"type": "string", "description": "Staff-only notes. Never put passwords here."},
		"portal_visible":         map[string]any{"type": "boolean", "description": "Show the tenant's licenses in the client's portal. Defaults to true."},
		"seats_follow_microsoft": map[string]any{"type": "boolean", "description": "Let each Microsoft Graph sync set subscription seats, and any agreement they bill, to Microsoft's count. Defaults to false."},
	}
	subscription := map[string]any{
		"product":      map[string]any{"type": "string", "description": "The license, such as Microsoft 365 Business Premium."},
		"sku":          map[string]any{"type": "string", "description": "Microsoft's part number, such as SPB."},
		"seats":        map[string]any{"type": "integer", "minimum": 0, "description": "Seats paid for."},
		"assigned":     map[string]any{"type": "integer", "minimum": 0, "description": "Seats given to users, if known."},
		"term":         map[string]any{"type": "string", "enum": terms},
		"renews_on":    day,
		"auto_renew":   map[string]any{"type": "boolean"},
		"cost":         map[string]any{"type": "string", "description": "What one seat costs the business a month, such as \"22.00\"."},
		"agreement_id": map[string]any{"type": "integer", "description": "The client's agreement whose count follows the seats."},
		"bills_as":     map[string]any{"type": "string", "enum": billsAs, "description": "users sets the agreement's user count; line sets the quantity of the add-on named in line; none bills nothing."},
		"line":         text,
	}
	billingNote := " When the subscription bills an agreement, the agreement's count changes to the seats from its next bill, which changes what the client pays, so confirm that with the user first."

	return []tools.Tool{
		{
			Name: "m365_list", Module: "m365", Title: "List Microsoft 365 tenants",
			Description: "Client Microsoft 365 tenants with their subscriptions, seat totals, unused seats, GDAP end dates, and " +
				"whether each subscription's seats match the agreement that bills them. Pass client_id for one client's.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "m365_get", Module: "m365", Title: "Get a Microsoft 365 tenant",
			Description: "One tenant with its admin access, notes, and subscriptions (seats, assigned, term, renewal, cost, and the agreement that bills them).",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"tenant_id": id}, "required": []string{"tenant_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "m365_create", Module: "m365", Title: "Add a Microsoft 365 tenant",
			Description: "Record a client's Microsoft 365 tenant. Its licenses show in the client's portal unless portal_visible is false, so confirm with the user before showing them.",
			Schema:      map[string]any{"type": "object", "properties": tenant, "required": []string{"client_id", "name", "domain"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "m365_update", Module: "m365", Title: "Change a Microsoft 365 tenant",
			Description: "Change a tenant's details, its GDAP end date, or move it to another client (which stops its subscriptions billing the old client's agreement). Send only the fields to change.",
			Schema:      map[string]any{"type": "object", "properties": with("tenant_id", tenant), "required": []string{"tenant_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "m365_add_subscription", Module: "m365", Title: "Add a Microsoft 365 subscription",
			Description: "Add a license subscription to a tenant." + billingNote,
			Schema:      map[string]any{"type": "object", "properties": with("tenant_id", subscription), "required": []string{"tenant_id", "product", "seats"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: addSubscriptionTool,
		},
		{
			Name: "m365_update_subscription", Module: "m365", Title: "Change a Microsoft 365 subscription",
			Description: "Change a subscription's seats, assigned count, term, renewal, cost, or the agreement that bills it. Send only the fields to change." + billingNote,
			Schema:      map[string]any{"type": "object", "properties": with("subscription_id", subscription), "required": []string{"subscription_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateSubscriptionTool,
		},
		{
			Name: "m365_sync", Module: "m365", Title: "Sync a Microsoft 365 tenant now",
			Description: "Read a connected tenant's licenses, users, and MFA registration from Microsoft Graph now, instead of waiting " +
				"for the nightly sync. Fills seats in use; with seats_follow_microsoft on, it also sets seats and any agreement they bill.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"tenant_id": id}, "required": []string{"tenant_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: syncTool,
		},
		{
			Name: "m365_list_users", Module: "m365", Title: "List a Microsoft 365 tenant's users",
			Description: "A tenant's users as the last Graph sync read them: sign-in name, enabled, licenses (SKU part numbers), " +
				"admin, and MFA registration (null when the tenant can't report it). Pass without_mfa to list only licensed, enabled users without MFA.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"tenant_id": id, "without_mfa": map[string]any{"type": "boolean"},
			}, "required": []string{"tenant_id"}},
			Permission: ViewPermission, Effect: tools.Read, Run: listUsersTool,
		},
	}
}

func syncTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[tenantRequest](call)
	if err != nil {
		return nil, err
	}
	tenant, err := toolTenant(ctx, call.User, input.TenantID, ManagePermission)
	if err != nil {
		return nil, err
	}
	synced, err := Sync(ctx, tenant, call.User)
	if err != nil {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	}

	return map[string]any{"synced": synced}, nil
}

func listUsersTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		TenantID   int64 `json:"tenant_id"`
		WithoutMFA bool  `json:"without_mfa"`
	}](call)
	if err != nil {
		return nil, err
	}
	tenant, err := toolTenant(ctx, call.User, input.TenantID, ViewPermission)
	if err != nil {
		return nil, err
	}
	users, err := usersOf(ctx, tenant)
	if err != nil {
		return nil, err
	}
	shown := []User{}
	for _, u := range users {
		if !input.WithoutMFA || (u.Licensed() && u.Enabled && u.MFARegistered != nil && !*u.MFARegistered) {
			shown = append(shown, u)
		}
	}

	return map[string]any{"summary": userSummary(users), "users": shown, "synced_at": tenant.GraphSyncedAt, "graph_error": tenant.GraphError}, nil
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
	query := model.Query[Tenant]().With("client").With("subscriptions").OrderBy("name")
	if call.User != nil {
		visible, err := visibleTenants(ctx, call.User, ViewPermission)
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

	return map[string]any{"tenants": summaries(ctx, found)}, nil
}

type tenantRequest struct {
	TenantID      int64      `json:"tenant_id"`
	ClientID      *int64     `json:"client_id"`
	Name          *string    `json:"name"`
	Domain        *string    `json:"domain"`
	DirectoryID   *string    `json:"directory_id"`
	AdminAccess   *string    `json:"admin_access"`
	GDAPExpiresOn *date.Date `json:"gdap_expires_on"`
	Notes         *string    `json:"notes"`
	PortalVisible *bool      `json:"portal_visible"`
	SeatsFollow   *bool      `json:"seats_follow_microsoft"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[tenantRequest](call)
	if err != nil {
		return nil, err
	}
	tenant, err := toolTenant(ctx, call.User, input.TenantID, ViewPermission)
	if err != nil {
		return nil, err
	}

	return detail(ctx, tenant), nil
}

func detail(ctx context.Context, tenant Tenant) map[string]any {
	row := summary(ctx, tenant)
	row["notes"] = tenant.Notes

	return map[string]any{"tenant": row}
}

func detailsOf(tenant Tenant) Details {
	return Details{
		Name: tenant.Name, Domain: tenant.Domain, TenantID: tenant.TenantID, AdminAccess: tenant.AdminAccess,
		GDAPExpiresOn: tenant.GDAPExpiresOn, Notes: tenant.Notes, PortalVisible: tenant.PortalVisible,
		SeatsFollowMicrosoft: tenant.SeatsFollowMicrosoft,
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
		return tools.InvalidInput("domain is required, such as contoso.onmicrosoft.com.")
	case !slices.Contains(adminAccesses, string(details.AdminAccess)):
		return tools.InvalidInput("admin_access must be gdap, admin_account, or none.")
	}

	return nil
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[tenantRequest](call)
	if err != nil {
		return nil, err
	}
	if input.ClientID == nil {
		return nil, tools.InvalidInput("client_id is required.")
	}
	details := apply(input, Details{AdminAccess: GDAP, PortalVisible: true})
	if err := checkDetails(details); err != nil {
		return nil, err
	}
	if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
		return nil, err
	}
	tenant, err := Add(ctx, *input.ClientID, details, call.User)
	if err != nil {
		return nil, err
	}

	return detail(ctx, tenant), nil
}

func apply(in tenantRequest, details Details) Details {
	if in.Name != nil {
		details.Name = *in.Name
	}
	if in.Domain != nil {
		details.Domain = *in.Domain
	}
	if in.DirectoryID != nil {
		details.TenantID = in.DirectoryID
	}
	if in.AdminAccess != nil {
		details.AdminAccess = AdminAccess(*in.AdminAccess)
	}
	if in.GDAPExpiresOn != nil {
		details.GDAPExpiresOn = in.GDAPExpiresOn
	}
	if in.Notes != nil {
		details.Notes = in.Notes
	}
	if in.PortalVisible != nil {
		details.PortalVisible = *in.PortalVisible
	}
	if in.SeatsFollow != nil {
		details.SeatsFollowMicrosoft = *in.SeatsFollow
	}

	return details
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[tenantRequest](call)
	if err != nil {
		return nil, err
	}
	tenant, err := toolTenant(ctx, call.User, input.TenantID, ManagePermission)
	if err != nil {
		return nil, err
	}
	details := apply(input, detailsOf(tenant))
	if err := checkDetails(details); err != nil {
		return nil, err
	}
	if input.ClientID != nil && *input.ClientID != tenant.ClientID {
		if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
			return nil, err
		}
		if tenant, err = MoveTo(ctx, tenant, *input.ClientID); err != nil {
			return nil, err
		}
	}
	if tenant, err = Change(ctx, tenant, details); err != nil {
		return nil, err
	}

	return detail(ctx, tenant), nil
}

type subscriptionRequest struct {
	TenantID       int64            `json:"tenant_id"`
	SubscriptionID int64            `json:"subscription_id"`
	Product        *string          `json:"product"`
	SKU            *string          `json:"sku"`
	Seats          *int             `json:"seats"`
	Assigned       *int             `json:"assigned"`
	Term           *string          `json:"term"`
	RenewsOn       *date.Date       `json:"renews_on"`
	AutoRenew      *bool            `json:"auto_renew"`
	Cost           *numeric.Decimal `json:"cost"`
	AgreementID    *int64           `json:"agreement_id"`
	BillsAs        *string          `json:"bills_as"`
	Line           *string          `json:"line"`
}

func (in subscriptionRequest) apply(plan Plan) Plan {
	if in.Product != nil {
		plan.Product = *in.Product
	}
	if in.SKU != nil {
		plan.SKU = in.SKU
	}
	if in.Seats != nil {
		plan.Seats = *in.Seats
	}
	if in.Assigned != nil {
		plan.Assigned = in.Assigned
	}
	if in.Term != nil {
		plan.Term = Term(*in.Term)
	}
	if in.RenewsOn != nil {
		plan.RenewsOn = in.RenewsOn
	}
	if in.AutoRenew != nil {
		plan.AutoRenew = *in.AutoRenew
	}
	if in.Cost != nil {
		plan.Cost = in.Cost
	}
	if in.AgreementID != nil {
		plan.AgreementID = in.AgreementID
	}
	if in.BillsAs != nil {
		plan.BillsAs = BillsAs(*in.BillsAs)
	}
	if in.Line != nil {
		plan.Line = in.Line
	}

	return plan
}

func planOf(s Subscription) Plan {
	return Plan{
		Product: s.Product, SKU: s.SKU, Seats: s.Seats, Assigned: s.Assigned, Term: s.Term, RenewsOn: s.RenewsOn,
		AutoRenew: s.AutoRenew, Cost: s.Cost, AgreementID: s.AgreementID, BillsAs: s.BillsAs, Line: s.Line,
	}
}

func checkPlan(plan Plan) error {
	switch {
	case plan.Product == "" || len(plan.Product) > 255:
		return tools.InvalidInput("product is required, 255 characters at most.")
	case plan.Seats < 0:
		return tools.InvalidInput("seats can't be negative.")
	case !slices.Contains(terms, string(plan.Term)):
		return tools.InvalidInput("term must be monthly, annual, or three_year.")
	case !slices.Contains(billsAs, string(plan.BillsAs)):
		return tools.InvalidInput("bills_as must be none, users, or line.")
	}

	return nil
}

func saveTool(ctx context.Context, call tools.Invocation, tenant Tenant, existing *Subscription, plan Plan) (any, error) {
	if err := checkPlan(plan); err != nil {
		return nil, err
	}
	var problem *BillingProblem
	if err := mayBill(ctx, call.User, tenant, plan, existing); errors.As(err, &problem) {
		return nil, tools.InvalidInput(problem.Message)
	} else if err != nil {
		return nil, err
	}
	saved, err := SaveSubscription(ctx, tenant, existing, plan, call.User)
	if err != nil {
		return nil, err
	}
	tenant, err = findTenant(ctx, tenant.ID)
	if err != nil {
		return nil, err
	}
	result := detail(ctx, tenant)
	result["subscription"], result["agreement_updated"] = subscriptionRow(ctx, saved.Subscription, true), saved.Billed

	return result, nil
}

func addSubscriptionTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[subscriptionRequest](call)
	if err != nil {
		return nil, err
	}
	tenant, err := toolTenant(ctx, call.User, input.TenantID, ManagePermission)
	if err != nil {
		return nil, err
	}

	return saveTool(ctx, call, tenant, nil, input.apply(Plan{Term: Monthly, AutoRenew: true, BillsAs: NotBilled}))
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
	tenant, err := toolTenant(ctx, call.User, subscription.TenantID, ManagePermission)
	if err != nil {
		return nil, err
	}

	return saveTool(ctx, call, tenant, &subscription, input.apply(planOf(subscription)))
}
