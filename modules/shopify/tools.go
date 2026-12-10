package shopify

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

func (*Shopify) Tools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	day := map[string]any{"type": "string", "description": "A date such as 2026-11-30."}
	month := map[string]any{"type": "string", "description": "A month such as 2026-11."}
	store := map[string]any{
		"client_id":       id,
		"website_id":      map[string]any{"type": "integer", "description": "The client's website the store runs, whose page then shows its sales."},
		"name":            map[string]any{"type": "string"},
		"shop":            map[string]any{"type": "string", "description": "The store's myshopify.com domain, such as tcb.myshopify.com."},
		"app_client_id":   map[string]any{"type": "string", "description": "The client ID of the custom app made for this store in the Shopify Dev Dashboard."},
		"app_secret":      map[string]any{"type": "string", "description": "The app's client secret. Only send it when the user gives it to you; it is encrypted and never shown again."},
		"share_percent":   map[string]any{"type": "string", "description": "The business's share of the store's gross profit, such as \"2\" for 2%. \"0\" removes the share."},
		"share_starts_on": day,
		"contract_id":     map[string]any{"type": "integer", "description": "The client's revenue share contract. A share can only be approved once this contract is signed; 0 unlinks it."},
		"exclude_pos":     map[string]any{"type": "boolean", "description": "Leave Shopify POS sales out of the share. Defaults to false: every channel that runs through Shopify counts."},
	}
	figures := " Figures come from Shopify's analytics: net sales are gross sales less discounts and returns, without tax, shipping, " +
		"duties, or fees; gross profit is the net sales of items with a cost per item less that cost, so sales of items without a cost " +
		"(net_sales_uncosted) are left out of it."

	return []tools.Tool{
		{
			Name: "shopify_list", Module: "shopify", Title: "List Shopify stores",
			Description: "Client Shopify stores with whether each is connected, its revenue share terms, the last read and any error, and " +
				"its last 30 days of orders, net sales, and gross profit. Pass client_id for one client's." + figures,
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "shopify_get", Module: "shopify", Title: "Get a Shopify store",
			Description: "One store with its terms, connection, last twelve months of sales and gross profit, and every month's revenue share." + figures,
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"store_id": id}, "required": []string{"store_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "shopify_get_sales", Module: "shopify", Title: "Get a Shopify store's daily sales",
			Description: "A store's daily orders, net sales, cost, and gross profit between two days (in the store's time zone), with totals. " +
				"Read nightly, so call shopify_sync first for days not read yet." + figures,
			Schema: map[string]any{"type": "object", "properties": map[string]any{"store_id": id, "from": day, "to": day},
				"required": []string{"store_id", "from", "to"}},
			Permission: ViewPermission, Effect: tools.Read, Run: salesTool,
		},
		{
			Name: "shopify_create", Module: "shopify", Title: "Add a Shopify store",
			Description: "Set up a client's Shopify store. It reads nothing until someone connects the store's app from its page in Tradehall, " +
				"or installs the app from its install link.",
			Schema: map[string]any{"type": "object", "properties": store,
				"required": []string{"client_id", "name", "shop", "app_client_id", "app_secret"}},
			Permission: ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "shopify_update", Module: "shopify", Title: "Change a Shopify store",
			Description: "Change a store's details or revenue share terms. Send only the fields to change. A new shop or app means " +
				"connecting the store again. The share terms set what the client is billed from the next draft, so confirm them with the user first.",
			Schema:     map[string]any{"type": "object", "properties": with("store_id", store), "required": []string{"store_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "shopify_sync", Module: "shopify", Title: "Read a Shopify store's sales now",
			Description: "Read a connected store's daily sales from Shopify now (days defaults to 7, at most 730), instead of waiting for the nightly read.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"store_id": id, "days": map[string]any{"type": "integer", "minimum": 1, "maximum": 730},
			}, "required": []string{"store_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: syncTool,
		},
		{
			Name: "shopify_list_shares", Module: "shopify", Title: "List Shopify revenue shares",
			Description: "Monthly revenue shares: the month's net sales, gross profit, percent, amount, and status (draft waits for review, " +
				"approved is billed on the client's next invoice, skipped isn't billed). Pass status or store_id to narrow it.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"store_id": id, "status": map[string]any{"type": "string", "enum": []string{string(Draft), string(Approved), string(Skipped)}},
			}},
			Permission: ApprovePermission, Effect: tools.Read, Run: listSharesTool,
		},
		{
			Name: "shopify_calculate_share", Module: "shopify", Title: "Work out a month's Shopify revenue share",
			Description: "Read a month's sales from Shopify again and save that month's revenue share as a draft for review, or recalculate " +
				"a draft. Doesn't bill anything. Tradehall drafts last month's share by itself on the 2nd.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"store_id": id, "month": month}, "required": []string{"store_id", "month"}},
			Permission: ApprovePermission, Effect: tools.Write, Run: calculateTool,
		},
		{
			Name: "shopify_approve_share", Module: "shopify", Title: "Approve a Shopify revenue share",
			Description: "Approve a draft revenue share, which adds it as a line to the client's next invoice, so it bills the client. " +
				"The store's linked contract must be signed first. " +
				"Confirm the month and amount with the user first.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"share_id": id}, "required": []string{"share_id"}},
			Permission: ApprovePermission, Effect: tools.Write, Run: approveTool,
		},
		{
			Name: "shopify_skip_share", Module: "shopify", Title: "Skip a Shopify revenue share",
			Description: "Mark a draft revenue share as not billed, with an optional note on why.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"share_id": id, "note": map[string]any{"type": "string"},
			}, "required": []string{"share_id"}},
			Permission: ApprovePermission, Effect: tools.Write, Run: skipTool,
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

type storeRequest struct {
	StoreID       int64            `json:"store_id"`
	ClientID      *int64           `json:"client_id"`
	WebsiteID     *int64           `json:"website_id"`
	Name          *string          `json:"name"`
	Shop          *string          `json:"shop"`
	AppClientID   *string          `json:"app_client_id"`
	AppSecret     *string          `json:"app_secret"`
	SharePercent  *numeric.Decimal `json:"share_percent"`
	ShareStartsOn *date.Date       `json:"share_starts_on"`
	ExcludePOS    *bool            `json:"exclude_pos"`
	ContractID    *int64           `json:"contract_id"`
	Days          int              `json:"days"`
	Month         string           `json:"month"`
	From          *date.Date       `json:"from"`
	To            *date.Date       `json:"to"`
}

func apply(in storeRequest, details Details) Details {
	if in.ClientID != nil {
		details.ClientID = *in.ClientID
	}
	if in.WebsiteID != nil {
		details.WebsiteID = in.WebsiteID
		if *in.WebsiteID == 0 {
			details.WebsiteID = nil
		}
	}
	if in.Name != nil {
		details.Name = *in.Name
	}
	if in.Shop != nil {
		details.Shop = *in.Shop
	}
	if in.AppClientID != nil {
		details.AppClientID = *in.AppClientID
	}
	if in.AppSecret != nil {
		details.AppSecret = *in.AppSecret
	}
	if in.SharePercent != nil {
		details.SharePercent = in.SharePercent
	}
	if in.ShareStartsOn != nil {
		details.ShareStartsOn = in.ShareStartsOn
	}
	if in.ExcludePOS != nil {
		details.ExcludePOS = *in.ExcludePOS
	}
	if in.ContractID != nil {
		details.ContractID = in.ContractID
		if *in.ContractID == 0 {
			details.ContractID = nil
		}
	}

	return details
}

// toolError turns a detail to fix or a refusal from Shopify into an answer the model can act on.
func toolError(err error) error {
	if bad, ok := IsInvalid(err); ok {
		return tools.InvalidInput(bad.Field + ": " + bad.Message)
	}
	if IsRefused(err) || errors.Is(err, ErrDecided) || errors.Is(err, ErrNoShare) || errors.Is(err, ErrUnsigned) {
		return &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	}

	return err
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Store]().With("client").OrderBy("name")
	if call.User != nil {
		visible, err := visibleStores(ctx, call.User, ViewPermission)
		if err != nil {
			return nil, err
		}
		query = query.Scope(visible)
	}
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	stores, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := summaries(ctx, stores)
	if err != nil {
		return nil, err
	}

	return map[string]any{"stores": rows}, nil
}

func detail(ctx context.Context, store Store) (map[string]any, error) {
	row, err := summary(ctx, store)
	if err != nil {
		return nil, err
	}
	byMonth, err := months(ctx, store)
	if err != nil {
		return nil, err
	}
	shares, err := model.Query[Share]().WhereEq("store_id", store.ID).OrderByDesc("month").Get(ctx)
	if err != nil {
		return nil, err
	}
	row["months"], row["shares"] = byMonth, shares

	return map[string]any{"store": row}, nil
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	store, err := toolStore(ctx, call.User, input.StoreID, ViewPermission)
	if err != nil {
		return nil, err
	}

	return detail(ctx, store)
}

func salesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	if input.From == nil || input.To == nil || input.To.Before(*input.From) {
		return nil, tools.InvalidInput("from and to are required, with to on or after from.")
	}
	if input.From.DaysUntil(*input.To) > 731 {
		return nil, tools.InvalidInput("Ask for two years of days at most.")
	}
	store, err := toolStore(ctx, call.User, input.StoreID, ViewPermission)
	if err != nil {
		return nil, err
	}
	totals, days, err := Between(ctx, store.ID, *input.From, *input.To)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"store_id": store.ID, "currency": store.Currency, "totals": totals, "uncosted_percent": round1(totals.UncostedShare()),
		"days": days, "synced_at": store.SyncedAt, "last_error": store.LastError,
	}, nil
}

func clientFor(ctx context.Context, user *models.User, clientID int64) error {
	if _, err := model.Find[models.Client](ctx, clientID); err != nil {
		return tools.NotFound("client")
	}
	if user == nil {
		return nil
	}
	allowed, err := access.MayUseForClient(ctx, user, ManagePermission, clientID)
	if err != nil {
		return err
	}
	if !allowed {
		return tools.NotFound("client")
	}

	return nil
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	if input.ClientID == nil {
		return nil, tools.InvalidInput("client_id is required.")
	}
	if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
		return nil, err
	}
	store, err := Add(ctx, apply(input, Details{}))
	if err != nil {
		return nil, toolError(err)
	}
	result, err := detail(ctx, store)
	if err != nil {
		return nil, err
	}
	result["setup"] = setup(ctx)

	return result, nil
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	store, err := toolStore(ctx, call.User, input.StoreID, ManagePermission)
	if err != nil {
		return nil, err
	}
	if input.ClientID != nil && *input.ClientID != store.ClientID {
		if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
			return nil, err
		}
	}
	if store, err = Change(ctx, store, apply(input, detailsOf(store))); err != nil {
		return nil, toolError(err)
	}

	return detail(ctx, store)
}

func syncTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	store, err := toolStore(ctx, call.User, input.StoreID, ManagePermission)
	if err != nil {
		return nil, err
	}
	days := input.Days
	if days == 0 {
		days = 7
	}
	_, read, err := SyncRecent(ctx, store, min(max(days, 1), 730))
	if err != nil {
		return nil, toolError(err)
	}
	if store, err = findStore(ctx, store.ID); err != nil {
		return nil, err
	}
	result, err := detail(ctx, store)
	if err != nil {
		return nil, err
	}
	result["days_read"] = read

	return result, nil
}

func listSharesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		StoreID *int64  `json:"store_id"`
		Status  *string `json:"status"`
	}](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Share]().With("store").OrderByDesc("month")
	if call.User != nil {
		visible, err := visibleShares(ctx, call.User, ApprovePermission)
		if err != nil {
			return nil, err
		}
		query = query.Scope(visible)
	}
	if input.StoreID != nil {
		query = query.WhereEq("store_id", *input.StoreID)
	}
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	shares, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"shares": shares}, nil
}

func calculateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[storeRequest](call)
	if err != nil {
		return nil, err
	}
	store, err := toolStore(ctx, call.User, input.StoreID, ApprovePermission)
	if err != nil {
		return nil, err
	}
	if _, err := ParseMonth(input.Month); err != nil {
		return nil, tools.InvalidInput(err.Error())
	}
	share, err := Calculate(ctx, store, input.Month)
	if err != nil {
		return nil, toolError(err)
	}

	return map[string]any{"share": share}, nil
}

type shareRequest struct {
	ShareID int64  `json:"share_id"`
	Note    string `json:"note"`
}

func approveTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[shareRequest](call)
	if err != nil {
		return nil, err
	}
	share, err := toolShare(ctx, call.User, input.ShareID, ApprovePermission)
	if err != nil {
		return nil, err
	}
	if share, err = Approve(ctx, share, call.User); err != nil {
		return nil, toolError(err)
	}

	return map[string]any{"share": share, "billed_on_next_invoice": share.BillableItemID != nil}, nil
}

func skipTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[shareRequest](call)
	if err != nil {
		return nil, err
	}
	share, err := toolShare(ctx, call.User, input.ShareID, ApprovePermission)
	if err != nil {
		return nil, err
	}
	if share, err = Skip(ctx, share, call.User, input.Note); err != nil {
		return nil, toolError(err)
	}

	return map[string]any{"share": share}, nil
}
