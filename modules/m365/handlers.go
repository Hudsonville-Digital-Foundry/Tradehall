package m365

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/lists"
	"tradehall/core/models"
	"tradehall/modules/agreements"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
}

type TenantForm struct {
	ClientID      int64      `json:"client_id"`
	Name          string     `json:"name"`
	Domain        string     `json:"domain"`
	TenantID      *string    `json:"tenant_id"`
	AdminAccess   string     `json:"admin_access"`
	GDAPExpiresOn *date.Date `json:"gdap_expires_on"`
	Notes         *string    `json:"notes"`
	PortalVisible bool       `json:"portal_visible"`
	SeatsFollow   bool       `json:"seats_follow_microsoft"`
}

func (f *TenantForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Domain, rule.Required, rule.Max(255)),
		rule.Field(&f.TenantID, rule.Max(64)),
		rule.Field(&f.AdminAccess, rule.Required, rule.In(adminAccesses...)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f TenantForm) details() Details {
	return Details{
		Name: f.Name, Domain: f.Domain, TenantID: f.TenantID, AdminAccess: AdminAccess(f.AdminAccess),
		GDAPExpiresOn: f.GDAPExpiresOn, Notes: f.Notes, PortalVisible: f.PortalVisible, SeatsFollowMicrosoft: f.SeatsFollow,
	}
}

type SubscriptionForm struct {
	Product     string           `json:"product"`
	SKU         *string          `json:"sku"`
	Seats       int              `json:"seats"`
	Assigned    *int             `json:"assigned"`
	Term        string           `json:"term"`
	RenewsOn    *date.Date       `json:"renews_on"`
	AutoRenew   bool             `json:"auto_renew"`
	Cost        *numeric.Decimal `json:"cost"`
	AgreementID *int64           `json:"agreement_id"`
	BillsAs     string           `json:"bills_as"`
	Line        *string          `json:"line"`
}

func (f *SubscriptionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Product, rule.Required, rule.Max(255)),
		rule.Field(&f.SKU, rule.Max(64)),
		rule.Field(&f.Seats, rule.Min(0), rule.Max(100_000)),
		rule.Field(&f.Term, rule.Required, rule.In(terms...)),
		rule.Field(&f.BillsAs, rule.Required, rule.In(billsAs...)),
		rule.Field(&f.Line, rule.Max(255)),
	)
}

func (f SubscriptionForm) plan() Plan {
	return Plan{
		Product: f.Product, SKU: f.SKU, Seats: f.Seats, Assigned: f.Assigned, Term: Term(f.Term), RenewsOn: f.RenewsOn,
		AutoRenew: f.AutoRenew, Cost: f.Cost, AgreementID: f.AgreementID, BillsAs: BillsAs(f.BillsAs), Line: f.Line,
	}
}

// billing is how a subscription's seats compare with what its agreement bills.
func billing(ctx context.Context, subscription Subscription) map[string]any {
	if subscription.AgreementID == nil {
		return nil
	}
	line := ""
	if subscription.Line != nil {
		line = *subscription.Line
	}
	agreement, billed, err := agreements.Seats(ctx, *subscription.AgreementID, line)
	if err != nil {
		return map[string]any{"agreement_id": subscription.AgreementID, "problem": err.Error()}
	}

	return map[string]any{
		"agreement_id": agreement.ID, "agreement": agreement.Name, "billed": billed, "matches": billed == subscription.Seats,
	}
}

func subscriptionRow(ctx context.Context, subscription Subscription, staff bool) map[string]any {
	row := map[string]any{
		"id": subscription.ID, "product": subscription.Product, "seats": subscription.Seats, "assigned": subscription.Assigned,
		"term": subscription.Term, "renews_on": subscription.RenewsOn, "auto_renew": subscription.AutoRenew,
	}
	if unused, ok := subscription.Unused(); ok {
		row["unused"] = unused
	}
	if staff {
		row["microsoft_seats"] = subscription.MicrosoftSeats
		row["sku"], row["cost"], row["agreement_id"], row["bills_as"], row["line"] = subscription.SKU, subscription.Cost,
			subscription.AgreementID, subscription.BillsAs, subscription.Line
		row["billing"] = billing(ctx, subscription)
	}

	return row
}

// summary is a tenant as lists, tools, and pages show it to staff.
func summary(ctx context.Context, tenant Tenant) map[string]any {
	seats, unused, mismatched := 0, 0, 0
	subscriptions := make([]map[string]any, len(tenant.Subscriptions))
	for i, subscription := range tenant.Subscriptions {
		row := subscriptionRow(ctx, subscription, true)
		subscriptions[i] = row
		seats += subscription.Seats
		if n, ok := subscription.Unused(); ok {
			unused += n
		}
		if b, ok := row["billing"].(map[string]any); ok && b["matches"] != true {
			mismatched++
		}
	}
	row := map[string]any{
		"id": tenant.ID, "client_id": tenant.ClientID, "client": tenant.Client, "name": tenant.Name, "domain": tenant.Domain,
		"tenant_id": tenant.TenantID, "admin_access": tenant.AdminAccess, "gdap_expires_on": tenant.GDAPExpiresOn,
		"portal_visible": tenant.PortalVisible, "subscriptions": subscriptions, "seats": seats, "unused": unused,
		"billing_mismatches": mismatched, "gdap_days_left": nil,
		"graph_consented_at": tenant.GraphConsentedAt, "graph_synced_at": tenant.GraphSyncedAt, "graph_error": tenant.GraphError,
		"seats_follow_microsoft": tenant.SeatsFollowMicrosoft,
	}
	if tenant.GDAPExpiresOn != nil {
		row["gdap_days_left"] = date.Today(ctx).DaysUntil(*tenant.GDAPExpiresOn)
	}

	return row
}

func summaries(ctx context.Context, found []Tenant) []map[string]any {
	rows := make([]map[string]any, len(found))
	for i, tenant := range found {
		rows[i] = summary(ctx, tenant)
	}

	return rows
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleTenants(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Tenant](r, clients, "m365_tenants.client_id")
	if err != nil {
		return web.Fail(err)
	}
	found, list, err := lists.Get(r, model.Query[Tenant]().Scope(visible).With("client").With("subscriptions"), lists.Spec[Tenant]{
		SearchPlaceholder: "Find a tenant, domain, or client",
		Search: func(q *model.Builder[Tenant], pattern string) *model.Builder[Tenant] {
			q = q.WhereLike("m365_tenants.name", pattern, false).OrWhereLike("m365_tenants.domain", pattern, false)

			return lists.OrClientNamed(q, "m365_tenants.client_id", pattern)
		},
		Sorts: map[string]string{
			"name": "lower(m365_tenants.name)", "client": lists.ClientName("m365_tenants.client_id"),
			"gdap": "m365_tenants.gdap_expires_on",
		},
		Sort: "name", Tiebreak: "m365_tenants.id",
		Filters: []lists.Filter[Tenant]{
			lists.Is[Tenant]("access", "Admin access", "m365_tenants.admin_access",
				lists.Option{Value: string(GDAP), Label: "GDAP"}, lists.Option{Value: string(AdminAccount), Label: "Admin account"},
				lists.Option{Value: string(NoAccess), Label: "None"}),
			{
				Key: "graph", Label: "Microsoft sync",
				Options: []lists.Option{{Value: "on", Label: "Connected"}, {Value: "off", Label: "Not connected"}},
				Apply: func(q *model.Builder[Tenant], value string) *model.Builder[Tenant] {
					if value == "off" {
						return q.WhereNull("m365_tenants.graph_consented_at")
					}

					return q.WhereNotNull("m365_tenants.graph_consented_at")
				},
			},
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("M365/Index", inertia.Props{"tenants": summaries(r, found), "list": list, "can_manage": canManage})
}

func formProps(r *web.Request) (inertia.Props, error) {
	choices, err := access.ScopeClients(r, models.CurrentUser(r), ManagePermission)
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(clients))
	for i, client := range clients {
		options[i] = map[string]any{"id": client.ID, "name": client.Name}
	}

	return inertia.Props{"clients": options}, nil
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
	props["tenant"], props["client_id"] = nil, query.Client

	return inertia.Render("M365/Form", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TenantForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	tenant, err := Add(r, input.ClientID, input.details(), user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Tenant added. Add its subscriptions next.")

	return web.Redirect(tenantPath(tenant))
}

// agreementOptions are the client's current agreements whose counts the user may set, with their
// add-ons, for the subscription form.
func agreementOptions(ctx context.Context, user *models.User, clientID int64) ([]map[string]any, error) {
	allowed, err := access.MayUseForClient(ctx, user, agreements.ManagePermission, clientID)
	if err != nil || !allowed {
		return []map[string]any{}, err
	}
	current, err := agreements.Active(ctx, clientID)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(current))
	for i, agreement := range current {
		lines := make([]string, len(agreement.Lines))
		for j, line := range agreement.Lines {
			lines[j] = line.Description
		}
		options[i] = map[string]any{
			"id": agreement.ID, "name": agreement.Name, "pricing": agreement.Pricing, "quantity": agreement.Quantity, "lines": lines,
		}
	}

	return options, nil
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, tenantRecord(tenant))
	if err != nil {
		return web.Fail(err)
	}
	options := []map[string]any{}
	if canManage {
		if options, err = agreementOptions(r, user, tenant.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	row := summary(r, tenant)
	row["notes"], row["notes_html"] = tenant.Notes, markdown.NoteOf(tenant.Notes)
	graph, err := graphProps(r, tenant, user, canManage)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("M365/Show", inertia.Props{"tenant": row, "can_manage": canManage, "agreements": options, "graph": graph})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	tenant.Subscriptions = nil
	props["tenant"], props["client_id"] = tenant, tenant.ClientID

	return inertia.Render("M365/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TenantForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ClientID != tenant.ClientID {
		if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
			return web.Fail(err)
		} else if !allowed {
			return web.Invalid("client_id", "Pick a client you look after.")
		}
		if tenant, err = MoveTo(r, tenant, input.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	if _, err := Change(r, tenant, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Tenant saved.")

	return web.Redirect(tenantPath(tenant))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, tenant); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Tenant removed.")

	return web.Redirect("/m365")
}

// mayBill checks the user may set the agreement the plan bills and that it fits the tenant.
func mayBill(ctx context.Context, user *models.User, tenant Tenant, plan Plan, existing *Subscription) error {
	if plan.AgreementID == nil || plan.BillsAs == NotBilled {
		return nil
	}
	unchanged := existing != nil && existing.AgreementID != nil && *existing.AgreementID == *plan.AgreementID &&
		existing.BillsAs == plan.BillsAs && existing.Seats == plan.Seats
	if !unchanged && user != nil {
		allowed, err := access.MayUseForClient(ctx, user, agreements.ManagePermission, tenant.ClientID)
		if err != nil {
			return err
		}
		if !allowed {
			return &BillingProblem{Field: "agreement_id", Message: "You can't change this client's agreements, so leave the seats unbilled or ask someone who can."}
		}
	}

	return CheckBilling(ctx, tenant, plan)
}

func saveSubscription(r *web.Request, existing *Subscription, tenant Tenant) *web.Response {
	user := models.CurrentUser(r)
	input, err := r.Validate[SubscriptionForm]()
	if err != nil {
		return web.Fail(err)
	}
	plan := input.plan()
	var problem *BillingProblem
	if err := mayBill(r, user, tenant, plan, existing); errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	saved, err := SaveSubscription(r, tenant, existing, plan, user)
	if err != nil {
		return web.Fail(err)
	}
	message := "Subscription saved."
	if saved.Billed {
		message += fmt.Sprintf(" The agreement now bills %d from its next bill.", saved.Subscription.Seats)
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect(tenantPath(tenant))
}

func storeSubscription(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return saveSubscription(r, nil, tenant)
}

func routeSubscription(r *web.Request) (Tenant, Subscription, error) {
	tenant, err := staffTenant(r, ManagePermission)
	if err != nil {
		return tenant, Subscription{}, err
	}
	subscription, err := model.Query[Subscription]().WhereEq("tenant_id", tenant.ID).Find(r, r.PathValue("subscription"))

	return tenant, subscription, err
}

func updateSubscription(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, subscription, err := routeSubscription(r)
	if err != nil {
		return web.Fail(err)
	}

	return saveSubscription(r, &subscription, tenant)
}

func destroySubscription(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	tenant, subscription, err := routeSubscription(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := RemoveSubscription(r, subscription); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Subscription removed. Its agreement still bills what it did.")

	return web.Redirect(tenantPath(tenant))
}

func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, ViewPermission, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleTenants(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Tenant]().Scope(visible).With("subscriptions").WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("M365/ClientTab", inertia.Props{"client": client, "tenants": summaries(r, found), "can_manage": canManage})
}

// portalIndex handles GET /portal/m365: the contact's tenants and their licenses, how many are in
// use, and when each renews. Costs, agreements, access, and notes stay out.
func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalTenants); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleTenants(r, user, portalTenants)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Tenant]().Scope(visible).With("subscriptions").WhereEq("portal_visible", true).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(found))
	for i, tenant := range found {
		subscriptions := make([]map[string]any, len(tenant.Subscriptions))
		for j, subscription := range tenant.Subscriptions {
			subscriptions[j] = subscriptionRow(r, subscription, false)
		}
		rows[i] = map[string]any{"id": tenant.ID, "name": tenant.Name, "domain": tenant.Domain, "subscriptions": subscriptions}
	}

	return inertia.Render("M365/Portal", inertia.Props{"tenants": rows})
}

// graphProps is the tenant's Microsoft Graph connection and its users as the last sync read them.
func graphProps(ctx context.Context, tenant Tenant, user *models.User, canManage bool) (map[string]any, error) {
	_, connected, err := savedApp(ctx)
	if err != nil {
		return nil, err
	}
	users, err := usersOf(ctx, tenant)
	if err != nil {
		return nil, err
	}
	props := map[string]any{"app_connected": connected, "consent_url": nil, "summary": userSummary(users), "users": users}
	if canManage && connected {
		link, err := ConsentLink(ctx, tenant, user)
		if err != nil {
			return nil, err
		}
		props["consent_url"] = link
	}

	return props, nil
}
