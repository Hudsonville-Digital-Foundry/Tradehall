package workspace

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
	"tradehall/core/models"
	"tradehall/modules/agreements"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
}

type CustomerForm struct {
	ClientID      int64   `json:"client_id"`
	Name          string  `json:"name"`
	Domain        string  `json:"domain"`
	AdminEmail    *string `json:"admin_email"`
	Notes         *string `json:"notes"`
	PortalVisible bool    `json:"portal_visible"`
	SeatsFollow   bool    `json:"seats_follow_assigned"`
}

func (f *CustomerForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Domain, rule.Required, rule.Max(255)),
		rule.Field(&f.AdminEmail, rule.Email, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f CustomerForm) details() Details {
	return Details{
		Name: f.Name, Domain: f.Domain, AdminEmail: f.AdminEmail, Notes: f.Notes, PortalVisible: f.PortalVisible,
		SeatsFollowAssigned: f.SeatsFollow,
	}
}

type SubscriptionForm struct {
	Product     string           `json:"product"`
	SKU         *string          `json:"sku"`
	Seats       int              `json:"seats"`
	Assigned    *int             `json:"assigned"`
	Plan        string           `json:"plan"`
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
		rule.Field(&f.Plan, rule.Required, rule.In(plans...)),
		rule.Field(&f.BillsAs, rule.Required, rule.In(billsAs...)),
		rule.Field(&f.Line, rule.Max(255)),
	)
}

func (f SubscriptionForm) terms() Terms {
	return Terms{
		Product: f.Product, SKU: f.SKU, Seats: f.Seats, Assigned: f.Assigned, Plan: Plan(f.Plan), RenewsOn: f.RenewsOn,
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
		"plan": subscription.Plan, "renews_on": subscription.RenewsOn, "auto_renew": subscription.AutoRenew,
	}
	if unused, ok := subscription.Unused(); ok {
		row["unused"] = unused
	}
	if staff {
		row["sku"], row["cost"], row["agreement_id"], row["bills_as"], row["line"] = subscription.SKU, subscription.Cost,
			subscription.AgreementID, subscription.BillsAs, subscription.Line
		row["billing"] = billing(ctx, subscription)
	}

	return row
}

// summary is a customer as lists, tools, and pages show it to staff.
func summary(ctx context.Context, customer Customer) map[string]any {
	seats, unused, mismatched := 0, 0, 0
	subscriptions := make([]map[string]any, len(customer.Subscriptions))
	for i, subscription := range customer.Subscriptions {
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
		"id": customer.ID, "client_id": customer.ClientID, "client": customer.Client, "name": customer.Name, "domain": customer.Domain,
		"admin_email": customer.AdminEmail, "google_id": customer.GoogleID, "portal_visible": customer.PortalVisible,
		"subscriptions": subscriptions, "seats": seats, "unused": unused, "billing_mismatches": mismatched,
		"connected_at": customer.ConnectedAt, "synced_at": customer.SyncedAt, "sync_error": customer.SyncError,
		"seats_follow_assigned": customer.SeatsFollowAssigned,
	}

	return row
}

func summaries(ctx context.Context, found []Customer) []map[string]any {
	rows := make([]map[string]any, len(found))
	for i, customer := range found {
		rows[i] = summary(ctx, customer)
	}

	return rows
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleCustomers(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Customer]().Scope(visible).With("client").With("subscriptions").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Workspace/Index", inertia.Props{"customers": summaries(r, found), "can_manage": canManage})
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
	props["customer"], props["client_id"] = nil, query.Client

	return inertia.Render("Workspace/Form", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CustomerForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	customer, err := Add(r, input.ClientID, input.details(), user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account added. Add its subscriptions next, or connect it and sync.")

	return web.Redirect(customerPath(customer))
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
	customer, err := staffCustomer(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, customerRecord(customer))
	if err != nil {
		return web.Fail(err)
	}
	options := []map[string]any{}
	if canManage {
		if options, err = agreementOptions(r, user, customer.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	row := summary(r, customer)
	row["notes"], row["notes_html"] = customer.Notes, markdown.NoteOf(customer.Notes)
	google, err := googleProps(r, customer)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Workspace/Show", inertia.Props{"customer": row, "can_manage": canManage, "agreements": options, "google": google})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, err := staffCustomer(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	customer.Subscriptions = nil
	props["customer"], props["client_id"] = customer, customer.ClientID

	return inertia.Render("Workspace/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, err := staffCustomer(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[CustomerForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ClientID != customer.ClientID {
		if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
			return web.Fail(err)
		} else if !allowed {
			return web.Invalid("client_id", "Pick a client you look after.")
		}
		if customer, err = MoveTo(r, customer, input.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	if _, err := Change(r, customer, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account saved.")

	return web.Redirect(customerPath(customer))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, err := staffCustomer(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, customer); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Account removed.")

	return web.Redirect("/workspace")
}

// mayBill checks the user may set the agreement the terms bill and that it fits the customer.
func mayBill(ctx context.Context, user *models.User, customer Customer, terms Terms, existing *Subscription) error {
	if terms.AgreementID == nil || terms.BillsAs == NotBilled {
		return nil
	}
	unchanged := existing != nil && existing.AgreementID != nil && *existing.AgreementID == *terms.AgreementID &&
		existing.BillsAs == terms.BillsAs && existing.Seats == terms.Seats
	if !unchanged && user != nil {
		allowed, err := access.MayUseForClient(ctx, user, agreements.ManagePermission, customer.ClientID)
		if err != nil {
			return err
		}
		if !allowed {
			return &BillingProblem{Field: "agreement_id", Message: "You can't change this client's agreements, so leave the seats unbilled or ask someone who can."}
		}
	}

	return CheckBilling(ctx, customer, terms)
}

func saveSubscription(r *web.Request, existing *Subscription, customer Customer) *web.Response {
	user := models.CurrentUser(r)
	input, err := r.Validate[SubscriptionForm]()
	if err != nil {
		return web.Fail(err)
	}
	terms := input.terms()
	var problem *BillingProblem
	if err := mayBill(r, user, customer, terms, existing); errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	saved, err := SaveSubscription(r, customer, existing, terms, user)
	if err != nil {
		return web.Fail(err)
	}
	message := "Subscription saved."
	if saved.Billed {
		message += fmt.Sprintf(" The agreement now bills %d from its next bill.", saved.Subscription.Seats)
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect(customerPath(customer))
}

func storeSubscription(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, err := staffCustomer(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return saveSubscription(r, nil, customer)
}

func routeSubscription(r *web.Request) (Customer, Subscription, error) {
	customer, err := staffCustomer(r, ManagePermission)
	if err != nil {
		return customer, Subscription{}, err
	}
	subscription, err := model.Query[Subscription]().WhereEq("customer_id", customer.ID).Find(r, r.PathValue("subscription"))

	return customer, subscription, err
}

func updateSubscription(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, subscription, err := routeSubscription(r)
	if err != nil {
		return web.Fail(err)
	}

	return saveSubscription(r, &subscription, customer)
}

func destroySubscription(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, subscription, err := routeSubscription(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := RemoveSubscription(r, subscription); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Subscription removed. Its agreement still bills what it did.")

	return web.Redirect(customerPath(customer))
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
	visible, err := visibleCustomers(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Customer]().Scope(visible).With("subscriptions").WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Workspace/ClientTab", inertia.Props{"client": client, "customers": summaries(r, found), "can_manage": canManage})
}

// portalIndex handles GET /portal/m365: the contact's customers and their licenses, how many are in
// use, and when each renews. Costs, agreements, access, and notes stay out.
func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalCustomers); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleCustomers(r, user, portalCustomers)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Customer]().Scope(visible).With("subscriptions").WhereEq("portal_visible", true).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(found))
	for i, customer := range found {
		subscriptions := make([]map[string]any, len(customer.Subscriptions))
		for j, subscription := range customer.Subscriptions {
			subscriptions[j] = subscriptionRow(r, subscription, false)
		}
		rows[i] = map[string]any{"id": customer.ID, "name": customer.Name, "domain": customer.Domain, "subscriptions": subscriptions}
	}

	return inertia.Render("Workspace/Portal", inertia.Props{"customers": rows})
}

// googleProps is the service account's delegation details and the account's users as the last
// sync read them.
func googleProps(ctx context.Context, customer Customer) (map[string]any, error) {
	account, connected, err := savedAccount(ctx)
	if err != nil {
		return nil, err
	}
	users, err := usersOf(ctx, customer)
	if err != nil {
		return nil, err
	}
	props := map[string]any{"account_connected": connected, "client_id": nil, "scopes": scopeList(), "summary": userSummary(users), "users": users}
	if connected {
		props["client_id"] = account.ClientID
	}

	return props, nil
}

// storeSync handles POST /workspace/{customer}/syncs: read the account from Google now.
func storeSync(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	customer, err := staffCustomer(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	synced, err := Sync(r, customer, user)
	if err != nil {
		return web.Back().WithError("google", err.Error())
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Synced %d licenses and %d users.", synced.Licenses, synced.Users))

	return web.Redirect(customerPath(customer))
}
