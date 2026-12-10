package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/modules/agreements"
)

// Details are what staff enter about an account.
type Details struct {
	Name          string
	Domain        string
	AdminEmail    *string
	Notes         *string
	PortalVisible bool
	// SeatsFollowAssigned lets a sync set seats to the licenses assigned in Google.
	SeatsFollowAssigned bool
}

func (d Details) values() db.Values {
	admin := blankNil(d.AdminEmail)
	if admin != nil {
		lower := strings.ToLower(*admin)
		admin = &lower
	}

	return db.Values{
		"name": strings.TrimSpace(d.Name), "domain": strings.ToLower(strings.TrimSpace(d.Domain)), "admin_email": admin,
		"notes": blankNil(d.Notes), "portal_visible": d.PortalVisible, "seats_follow_assigned": d.SeatsFollowAssigned,
	}
}

// Add records a client's Google Workspace account.
func Add(ctx context.Context, clientID int64, details Details, by *models.User) (Customer, error) {
	values := details.values()
	now := date.Now(ctx)
	values["client_id"], values["created_at"], values["updated_at"] = clientID, now, now
	id, err := db.Table("workspace_customers").InsertGetID(ctx, values)
	if err != nil {
		return Customer{}, err
	}
	customer, err := findCustomer(ctx, id)
	if err != nil {
		return customer, err
	}
	if err := record(ctx, customer, by, "Added the Google Workspace account "+customer.Name+"."); err != nil {
		return customer, err
	}

	return customer, catalog.Publish(ctx, "workspace.customer_added", &customer.ClientID, map[string]any{"customer": payload(customer)})
}

// Change saves new details. A new domain or admin means the next sync connects again.
func Change(ctx context.Context, customer Customer, details Details) (Customer, error) {
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	admin, _ := values["admin_email"].(*string)
	if values["domain"] != customer.Domain || deref(admin) != deref(customer.AdminEmail) {
		values["connected_at"], values["google_id"] = nil, nil
	}
	if _, err := db.Table("workspace_customers").WhereEq("id", customer.ID).Update(ctx, values); err != nil {
		return customer, err
	}

	return findCustomer(ctx, customer.ID)
}

// MoveTo gives an account to another client. Its subscriptions stop billing an agreement, since
// the agreement belongs to the old client.
func MoveTo(ctx context.Context, customer Customer, clientID int64) (Customer, error) {
	now := date.Now(ctx)
	if _, err := db.Table("workspace_customers").WhereEq("id", customer.ID).Update(ctx, db.Values{"client_id": clientID, "updated_at": now}); err != nil {
		return customer, err
	}
	if _, err := db.Table("workspace_subscriptions").WhereEq("customer_id", customer.ID).Update(ctx, db.Values{
		"agreement_id": nil, "bills_as": string(NotBilled), "line": nil, "updated_at": now,
	}); err != nil {
		return customer, err
	}

	return findCustomer(ctx, customer.ID)
}

// Remove deletes an account, its subscriptions, and its synced users. Agreements keep what they bill.
func Remove(ctx context.Context, customer Customer) error {
	return model.Delete(ctx, &customer)
}

// Terms are what staff enter about a subscription.
type Terms struct {
	Product     string
	SKU         *string
	Seats       int
	Assigned    *int
	Plan        Plan
	RenewsOn    *date.Date
	AutoRenew   bool
	Cost        *numeric.Decimal
	AgreementID *int64
	BillsAs     BillsAs
	Line        *string
}

func (t Terms) values() db.Values {
	plan := t.Plan
	if !slices.Contains(plans, string(plan)) {
		plan = Flexible
	}
	bills, agreement, line := t.BillsAs, t.AgreementID, blankNil(t.Line)
	if !slices.Contains(billsAs, string(bills)) || agreement == nil {
		bills = NotBilled
	}
	if bills == NotBilled {
		agreement = nil
	}
	if bills != AsLine {
		line = nil
	}

	return db.Values{
		"product": strings.TrimSpace(t.Product), "sku": blankNil(t.SKU), "seats": max(t.Seats, 0), "assigned": t.Assigned,
		"plan": string(plan), "renews_on": t.RenewsOn, "auto_renew": t.AutoRenew, "cost": t.Cost,
		"agreement_id": agreement, "bills_as": string(bills), "line": line,
	}
}

// BillingProblem is why a subscription can't bill the agreement it names, and which field to fix.
type BillingProblem struct {
	Field   string
	Message string
}

func (p *BillingProblem) Error() string { return p.Message }

// CheckBilling says what's wrong with where a subscription's seats are billed, if anything.
func CheckBilling(ctx context.Context, customer Customer, terms Terms) error {
	if terms.AgreementID == nil || terms.BillsAs == NotBilled || terms.BillsAs == "" {
		return nil
	}
	current, err := agreements.Active(ctx, customer.ClientID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(current, func(a agreements.Agreement) bool { return a.ID == *terms.AgreementID })
	if i < 0 {
		return &BillingProblem{Field: "agreement_id", Message: "Pick one of the client's current agreements."}
	}
	line := ""
	if terms.BillsAs == AsLine {
		if blankNil(terms.Line) == nil {
			return &BillingProblem{Field: "line", Message: "Name the agreement's add-on that bills these seats."}
		}
		line = *terms.Line
	}
	_, _, err = agreements.Seats(ctx, current[i].ID, line)
	switch {
	case errors.Is(err, agreements.ErrNoSuchLine):
		return &BillingProblem{Field: "line", Message: fmt.Sprintf("The %s agreement has no add-on called %q.", current[i].Name, line)}
	case errors.Is(err, agreements.ErrFlatPrice):
		return &BillingProblem{Field: "bills_as", Message: fmt.Sprintf("The %s agreement has a flat price, so bill the seats as one of its add-ons.", current[i].Name)}
	}

	return err
}

// Saved is what saving a subscription did.
type Saved struct {
	Subscription Subscription `json:"subscription"`
	// Billed says the agreement's count was changed to match the seats.
	Billed bool `json:"agreement_updated"`
}

// SaveSubscription adds a subscription to an account, or changes one when existing is set. When
// its seats bill an agreement, the agreement's count follows them from its next bill. Check the
// terms with CheckBilling first.
func SaveSubscription(ctx context.Context, customer Customer, existing *Subscription, terms Terms, by *models.User) (Saved, error) {
	values := terms.values()
	now := date.Now(ctx)
	values["updated_at"] = now
	before := 0
	var saved Saved
	err := db.Transaction(ctx, func(ctx context.Context) error {
		id := int64(0)
		if existing == nil {
			values["customer_id"], values["created_at"] = customer.ID, now
			inserted, err := db.Table("workspace_subscriptions").InsertGetID(ctx, values)
			if err != nil {
				return err
			}
			id = inserted
		} else {
			id, before = existing.ID, existing.Seats
			if dateString(values["renews_on"].(*date.Date)) != dateString(existing.RenewsOn) {
				values["renewal_reminder"] = nil
			}
			if _, err := db.Table("workspace_subscriptions").WhereEq("id", id).Update(ctx, values); err != nil {
				return err
			}
		}
		subscription, err := model.Find[Subscription](ctx, id)
		if err != nil {
			return err
		}
		saved.Subscription = subscription
		if subscription.AgreementID != nil {
			if saved.Billed, err = agreements.SetSeats(ctx, *subscription.AgreementID, deref(subscription.Line), subscription.Seats, by); err != nil {
				return err
			}
		}
		if existing != nil && before == subscription.Seats {
			return nil
		}
		if err := record(ctx, customer, by, fmt.Sprintf("%s: %s seats of %s.", customer.Name, seatChange(existing, before, subscription.Seats), subscription.Product)); err != nil {
			return err
		}

		return catalog.Publish(ctx, "workspace.seats_changed", &customer.ClientID, map[string]any{
			"customer": payload(customer), "subscription": subscriptionPayload(subscription), "seats_before": before,
		})
	})

	return saved, err
}

// RemoveSubscription deletes a subscription. Its agreement keeps billing what it did.
func RemoveSubscription(ctx context.Context, subscription Subscription) error {
	return model.Delete(ctx, &subscription)
}

func seatChange(existing *Subscription, before, after int) string {
	if existing == nil {
		return fmt.Sprintf("added %d", after)
	}

	return fmt.Sprintf("%d to %d", before, after)
}

func record(ctx context.Context, customer Customer, by *models.User, description string) error {
	entry := activity.Entry{ClientID: customer.ClientID, Module: "workspace", Description: description, URL: customerPath(customer)}
	if by != nil {
		entry.UserID = &by.ID
	}
	_, err := activity.Record(ctx, entry)

	return err
}

func payload(c Customer) map[string]any {
	return map[string]any{
		"id": c.ID, "client_id": c.ClientID, "name": c.Name, "domain": c.Domain, "google_id": c.GoogleID,
		"admin_email": c.AdminEmail, "portal_visible": c.PortalVisible, "path": customerPath(c),
	}
}

func subscriptionPayload(s Subscription) map[string]any {
	return map[string]any{
		"id": s.ID, "customer_id": s.CustomerID, "product": s.Product, "sku": s.SKU, "seats": s.Seats, "assigned": s.Assigned,
		"plan": s.Plan, "renews_on": s.RenewsOn, "auto_renew": s.AutoRenew, "agreement_id": s.AgreementID, "bills_as": s.BillsAs,
	}
}

func customerPath(c Customer) string {
	return fmt.Sprintf("/workspace/%d", c.ID)
}

func dateString(d *date.Date) string {
	if d == nil {
		return ""
	}

	return d.String()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

func blankNil(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}
