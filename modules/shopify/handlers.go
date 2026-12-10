package shopify

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/models"
	"tradehall/modules/contracts"
	"tradehall/modules/websites"
)

// summary is a store as lists, tools, and pages show it to staff, with its last 30 days.
func summary(ctx context.Context, store Store) (map[string]any, error) {
	today := storeToday(ctx, store)
	totals, _, err := Between(ctx, store.ID, today.AddDays(-30), today.AddDays(-1))
	if err != nil {
		return nil, err
	}

	contract, err := contractSummary(ctx, store)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"contract_id": store.ContractID, "contract": contract,
		"id": store.ID, "client_id": store.ClientID, "client": store.Client, "website_id": store.WebsiteID, "name": store.Name,
		"shop": store.Shop, "app_client_id": store.AppClientID, "connected": store.Connected(), "connected_at": store.ConnectedAt,
		"scopes": store.Scopes, "currency": store.Currency, "timezone": store.Timezone, "synced_at": store.SyncedAt,
		"last_error": store.LastError, "share_percent": store.SharePercent, "share_starts_on": store.ShareStartsOn,
		"exclude_pos": store.ExcludePOS, "last_30_days": totals, "uncosted_percent": round1(totals.UncostedShare()),
	}, nil
}

func round1(f float64) float64 {
	return float64(int64(f*10+0.5)) / 10
}

func summaries(ctx context.Context, stores []Store) ([]map[string]any, error) {
	rows := make([]map[string]any, len(stores))
	for i, store := range stores {
		row, err := summary(ctx, store)
		if err != nil {
			return nil, err
		}
		rows[i] = row
	}

	return rows, nil
}

// months adds up a store's last twelve months, newest first.
func months(ctx context.Context, store Store) ([]map[string]any, error) {
	today := storeToday(ctx, store)
	first := date.Date{Year: today.Year, Month: today.Month, Day: 1}
	rows := []map[string]any{}
	for i := range 12 {
		start := first.AddMonths(-i)
		totals, _, err := Between(ctx, store.ID, start, start.AddMonths(1).AddDays(-1))
		if err != nil {
			return nil, err
		}
		if totals.Days == 0 {
			continue
		}
		rows = append(rows, map[string]any{
			"month": start.Format("2006-01"), "label": monthLabel(start), "totals": totals, "uncosted_percent": round1(totals.UncostedShare()),
		})
	}

	return rows, nil
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleStores(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Store](r, clients, "shopify_stores.client_id")
	if err != nil {
		return web.Fail(err)
	}
	stores, list, err := lists.Get(r, model.Query[Store]().Scope(visible).With("client"), lists.Spec[Store]{
		SearchPlaceholder: "Find a store or client",
		Search: func(q *model.Builder[Store], pattern string) *model.Builder[Store] {
			q = q.WhereLike("shopify_stores.name", pattern, false).OrWhereLike("shopify_stores.shop", pattern, false)

			return lists.OrClientNamed(q, "shopify_stores.client_id", pattern)
		},
		Sorts:    map[string]string{"name": "lower(shopify_stores.name)", "client": lists.ClientName("shopify_stores.client_id")},
		Sort:     "name",
		Tiebreak: "shopify_stores.id",
		Filters:  []lists.Filter[Store]{client},
	})
	if err != nil {
		return web.Fail(err)
	}
	rows, err := summaries(r, stores)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	canApprove, err := user.Can(r, ApprovePermission)
	if err != nil {
		return web.Fail(err)
	}
	drafts := []Share{}
	if canApprove {
		scope, err := visibleShares(r, user, ApprovePermission)
		if err != nil {
			return web.Fail(err)
		}
		if drafts, err = model.Query[Share]().Scope(scope).With("store").WhereEq("status", Draft).OrderBy("month").Get(r); err != nil {
			return web.Fail(err)
		}
	}

	unsigned := []int64{}
	for _, share := range drafts {
		if share.Store == nil {
			continue
		}
		if ok, err := signed(r, *share.Store); err != nil {
			return web.Fail(err)
		} else if !ok {
			unsigned = append(unsigned, share.StoreID)
		}
	}

	return inertia.Render("Shopify/Index", inertia.Props{
		"stores": rows, "list": list, "drafts": drafts, "can_manage": canManage, "can_approve": canApprove,
		"unsigned_store_ids": unsigned,
	})
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	store, err := staffStore(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	row, err := summary(r, store)
	if err != nil {
		return web.Fail(err)
	}
	byMonth, err := months(r, store)
	if err != nil {
		return web.Fail(err)
	}
	shares, err := model.Query[Share]().WhereEq("store_id", store.ID).OrderByDesc("month").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, clientRecord(store.ClientID))
	if err != nil {
		return web.Fail(err)
	}
	canApprove, err := access.Allows(r, user, ApprovePermission, clientRecord(store.ClientID))
	if err != nil {
		return web.Fail(err)
	}
	today := storeToday(r, store)
	lastMonth := date.Date{Year: today.Year, Month: today.Month, Day: 1}.AddMonths(-1).Format("2006-01")

	return inertia.Render("Shopify/Show", inertia.Props{
		"store": row, "months": byMonth, "shares": shares, "can_manage": canManage, "can_approve": canApprove,
		"setup": setup(r), "last_month": lastMonth,
	})
}

// setup is what the app needs in the Shopify Dev Dashboard to reach this installation.
func setup(ctx context.Context) map[string]any {
	return map[string]any{"app_url": AppURL(ctx), "callback_url": CallbackURL(ctx), "scopes": Scopes, "api_version": APIVersion}
}

type StoreForm struct {
	ClientID      int64            `json:"client_id"`
	WebsiteID     *int64           `json:"website_id"`
	Name          string           `json:"name"`
	Shop          string           `json:"shop"`
	AppClientID   string           `json:"app_client_id"`
	AppSecret     string           `json:"app_secret"`
	SharePercent  *numeric.Decimal `json:"share_percent"`
	ShareStartsOn *date.Date       `json:"share_starts_on"`
	ExcludePOS    bool             `json:"exclude_pos"`
	ContractID    *int64           `json:"contract_id"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Shop, rule.Required, rule.Max(255)),
		rule.Field(&f.AppClientID, rule.Required, rule.Max(255)),
		rule.Field(&f.AppSecret, rule.Max(255)),
	)
}

func (f StoreForm) details() Details {
	return Details{
		ClientID: f.ClientID, WebsiteID: f.WebsiteID, Name: f.Name, Shop: f.Shop, AppClientID: f.AppClientID, AppSecret: f.AppSecret,
		SharePercent: f.SharePercent, ShareStartsOn: f.ShareStartsOn, ExcludePOS: f.ExcludePOS, ContractID: f.ContractID,
	}
}

func formProps(r *web.Request) (inertia.Props, error) {
	user := models.CurrentUser(r)
	choices, err := access.ScopeClients(r, user, ManagePermission)
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(clients))
	ids := make([]int64, len(clients))
	for i, client := range clients {
		options[i] = map[string]any{"id": client.ID, "name": client.Name}
		ids[i] = client.ID
	}
	sites := []websites.Website{}
	if len(ids) > 0 {
		if sites, err = model.Query[websites.Website]().WhereIn("client_id", ids).OrderBy("name").Get(r); err != nil {
			return nil, err
		}
	}
	siteOptions := make([]map[string]any, len(sites))
	for i, site := range sites {
		siteOptions[i] = map[string]any{"id": site.ID, "client_id": site.ClientID, "name": site.Name, "url": site.URL}
	}

	agreements := []contracts.Contract{}
	if len(ids) > 0 {
		if agreements, err = model.Query[contracts.Contract]().WhereIn("client_id", ids).OrderByDesc("id").Get(r); err != nil {
			return nil, err
		}
	}
	contractOptions := make([]map[string]any, len(agreements))
	for i, contract := range agreements {
		contractOptions[i] = map[string]any{
			"id": contract.ID, "client_id": contract.ClientID, "number": contract.Number, "title": contract.Title, "status": contract.Status,
		}
	}

	return inertia.Props{"clients": options, "websites": siteOptions, "contracts": contractOptions, "setup": setup(r)}, nil
}

type CreateQuery struct {
	Client  *int64 `json:"client"`
	Website *int64 `json:"website"`
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["store"], props["client_id"], props["website_id"] = nil, query.Client, query.Website

	return inertia.Render("Shopify/Form", props)
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	store, err := staffStore(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["store"], props["client_id"], props["website_id"] = store, store.ClientID, store.WebsiteID

	return inertia.Render("Shopify/Form", props)
}

func invalid(err error) *web.Response {
	if bad, ok := IsInvalid(err); ok {
		return web.Invalid(bad.Field, bad.Message)
	}

	return web.Fail(err)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := access.AuthorizeRecord(r, user, ManagePermission, clientRecord(form.ClientID)); err != nil {
		return web.Fail(err)
	}
	added, err := Add(r, form.details())
	if err != nil {
		return invalid(err)
	}
	inertia.Flash(r, "toast", "Added "+added.Name+". Connect it next.")

	return web.Redirect(storePath(added))
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	current, err := staffStore(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.ClientID != current.ClientID {
		if err := access.AuthorizeRecord(r, user, ManagePermission, clientRecord(form.ClientID)); err != nil {
			return web.Fail(err)
		}
	}
	changed, err := Change(r, current, form.details())
	if err != nil {
		return invalid(err)
	}
	message := "Saved."
	if current.Connected() && !changed.Connected() {
		message = "Saved. The app changed, so connect the store again."
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect(storePath(changed))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	store, err := staffStore(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, store); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Removed "+store.Name+". Uninstall its app in Shopify too.")

	return web.Redirect("/shopify")
}

// storeSync handles POST /shopify/{store}/syncs: read the last 90 days of sales now.
func storeSync(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	store, err := staffStore(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if _, read, err := SyncRecent(r, store, backfillDays(r, store)); err != nil {
		inertia.Flash(r, "toast", "Shopify didn't answer: "+err.Error())
	} else {
		inertia.Flash(r, "toast", fmt.Sprintf("Read %d days of sales.", read))
	}

	return web.Redirect(storePath(store))
}

type ShareForm struct {
	Month string `json:"month"`
}

func (f *ShareForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Month, rule.Required, rule.Max(7)))
}

// storeShare handles POST /shopify/{store}/shares: work out a month's share as a draft.
func storeShare(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ApprovePermission); err != nil {
		return web.Fail(err)
	}
	store, err := staffStore(r, ApprovePermission)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ShareForm]()
	if err != nil {
		return web.Fail(err)
	}
	share, err := Calculate(r, store, form.Month)
	switch {
	case err != nil && (errors.Is(err, ErrNoShare) || errors.Is(err, ErrDecided) || strings.HasPrefix(err.Error(), "month must")):
		return web.Invalid("month", err.Error())
	case err != nil && IsRefused(err):
		return web.Invalid("month", "Shopify didn't answer: "+err.Error())
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Worked out %s: %s to review.", share.Month, share.Amount.String()))

	return web.Redirect(storePath(store))
}

type ShareDecision struct {
	Status string  `json:"status"`
	Note   *string `json:"note"`
}

func (f *ShareDecision) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In(string(Approved), string(Skipped))),
		rule.Field(&f.Note, rule.Max(1000)),
	)
}

// updateShare handles PUT /shopify/shares/{share}: approve a draft for billing, or skip it.
func updateShare(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ApprovePermission); err != nil {
		return web.Fail(err)
	}
	share, err := staffShare(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ShareDecision]()
	if err != nil {
		return web.Fail(err)
	}
	note := ""
	if form.Note != nil {
		note = *form.Note
	}
	message := "Approved. It goes on the client's next invoice."
	if ShareStatus(form.Status) == Skipped {
		_, err = Skip(r, share, user, note)
		message = "Skipped."
	} else {
		share, err = Approve(r, share, user)
		if err == nil && share.BillableItemID == nil {
			message = "Approved. There was no profit to bill."
		}
	}
	if errors.Is(err, ErrDecided) || errors.Is(err, ErrUnsigned) {
		return web.Invalid("status", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", message)

	return web.Back()
}
