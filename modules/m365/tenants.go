package m365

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

// Details are what staff enter about a tenant.
type Details struct {
	Name          string
	Domain        string
	TenantID      *string
	AdminAccess   AdminAccess
	GDAPExpiresOn *date.Date
	Notes         *string
	PortalVisible bool
	// SeatsFollowMicrosoft lets a sync set seats to what Microsoft reports.
	SeatsFollowMicrosoft bool
}

func (d Details) values() db.Values {
	access := d.AdminAccess
	if !slices.Contains(adminAccesses, string(access)) {
		access = GDAP
	}
	expires := d.GDAPExpiresOn
	if access != GDAP {
		expires = nil
	}

	return db.Values{
		"name": strings.TrimSpace(d.Name), "domain": strings.ToLower(strings.TrimSpace(d.Domain)), "tenant_id": blankNil(d.TenantID),
		"admin_access": string(access), "gdap_expires_on": expires, "notes": blankNil(d.Notes), "portal_visible": d.PortalVisible,
		"seats_follow_microsoft": d.SeatsFollowMicrosoft,
	}
}

// Add records a client's Microsoft 365 tenant.
func Add(ctx context.Context, clientID int64, details Details, by *models.User) (Tenant, error) {
	values := details.values()
	now := date.Now(ctx)
	values["client_id"], values["created_at"], values["updated_at"] = clientID, now, now
	id, err := db.Table("m365_tenants").InsertGetID(ctx, values)
	if err != nil {
		return Tenant{}, err
	}
	tenant, err := findTenant(ctx, id)
	if err != nil {
		return tenant, err
	}
	if err := record(ctx, tenant, by, "Added the Microsoft 365 tenant "+tenant.Name+"."); err != nil {
		return tenant, err
	}

	return tenant, catalog.Publish(ctx, "m365.tenant_added", &tenant.ClientID, map[string]any{"tenant": payload(tenant)})
}

// Change saves new details. A new GDAP end date starts its reminders over.
func Change(ctx context.Context, tenant Tenant, details Details) (Tenant, error) {
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	if dateString(values["gdap_expires_on"].(*date.Date)) != dateString(tenant.GDAPExpiresOn) {
		values["gdap_reminder"] = nil
	}
	if _, err := db.Table("m365_tenants").WhereEq("id", tenant.ID).Update(ctx, values); err != nil {
		return tenant, err
	}

	return findTenant(ctx, tenant.ID)
}

// MoveTo gives a tenant to another client. Its subscriptions stop billing an agreement, since the
// agreement belongs to the old client.
func MoveTo(ctx context.Context, tenant Tenant, clientID int64) (Tenant, error) {
	now := date.Now(ctx)
	if _, err := db.Table("m365_tenants").WhereEq("id", tenant.ID).Update(ctx, db.Values{"client_id": clientID, "updated_at": now}); err != nil {
		return tenant, err
	}
	if _, err := db.Table("m365_subscriptions").WhereEq("tenant_id", tenant.ID).Update(ctx, db.Values{
		"agreement_id": nil, "bills_as": string(NotBilled), "line": nil, "updated_at": now,
	}); err != nil {
		return tenant, err
	}

	return findTenant(ctx, tenant.ID)
}

// Remove deletes a tenant and its subscriptions. Agreements keep what they bill.
func Remove(ctx context.Context, tenant Tenant) error {
	return model.Delete(ctx, &tenant)
}

// Plan is what staff enter about a subscription.
type Plan struct {
	Product     string
	SKU         *string
	Seats       int
	Assigned    *int
	Term        Term
	RenewsOn    *date.Date
	AutoRenew   bool
	Cost        *numeric.Decimal
	AgreementID *int64
	BillsAs     BillsAs
	Line        *string
}

func (p Plan) values() db.Values {
	term := p.Term
	if !slices.Contains(terms, string(term)) {
		term = Monthly
	}
	bills, agreement, line := p.BillsAs, p.AgreementID, blankNil(p.Line)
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
		"product": strings.TrimSpace(p.Product), "sku": blankNil(p.SKU), "seats": max(p.Seats, 0), "assigned": p.Assigned,
		"term": string(term), "renews_on": p.RenewsOn, "auto_renew": p.AutoRenew, "cost": p.Cost,
		"agreement_id": agreement, "bills_as": string(bills), "line": line,
	}
}

// BillingProblem is why a subscription can't bill the agreement it names, and which field to fix.
type BillingProblem struct {
	Field   string
	Message string
}

func (p *BillingProblem) Error() string { return p.Message }

// CheckBilling says what's wrong with where a plan's seats are billed, if anything.
func CheckBilling(ctx context.Context, tenant Tenant, plan Plan) error {
	if plan.AgreementID == nil || plan.BillsAs == NotBilled || plan.BillsAs == "" {
		return nil
	}
	current, err := agreements.Active(ctx, tenant.ClientID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(current, func(a agreements.Agreement) bool { return a.ID == *plan.AgreementID })
	if i < 0 {
		return &BillingProblem{Field: "agreement_id", Message: "Pick one of the client's current agreements."}
	}
	line := ""
	if plan.BillsAs == AsLine {
		if blankNil(plan.Line) == nil {
			return &BillingProblem{Field: "line", Message: "Name the agreement's add-on that bills these seats."}
		}
		line = *plan.Line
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

// SaveSubscription adds a subscription to a tenant, or changes one when existing is set. When its
// seats bill an agreement, the agreement's count follows them from its next bill. Check the plan
// with CheckBilling first.
func SaveSubscription(ctx context.Context, tenant Tenant, existing *Subscription, plan Plan, by *models.User) (Saved, error) {
	values := plan.values()
	now := date.Now(ctx)
	values["updated_at"] = now
	before := 0
	var saved Saved
	err := db.Transaction(ctx, func(ctx context.Context) error {
		id := int64(0)
		if existing == nil {
			values["tenant_id"], values["created_at"] = tenant.ID, now
			inserted, err := db.Table("m365_subscriptions").InsertGetID(ctx, values)
			if err != nil {
				return err
			}
			id = inserted
		} else {
			id, before = existing.ID, existing.Seats
			if dateString(values["renews_on"].(*date.Date)) != dateString(existing.RenewsOn) {
				values["renewal_reminder"] = nil
			}
			if _, err := db.Table("m365_subscriptions").WhereEq("id", id).Update(ctx, values); err != nil {
				return err
			}
		}
		subscription, err := model.Find[Subscription](ctx, id)
		if err != nil {
			return err
		}
		saved.Subscription = subscription
		if subscription.AgreementID != nil {
			line := ""
			if subscription.Line != nil {
				line = *subscription.Line
			}
			if saved.Billed, err = agreements.SetSeats(ctx, *subscription.AgreementID, line, subscription.Seats, by); err != nil {
				return err
			}
		}
		if existing != nil && before == subscription.Seats {
			return nil
		}
		if err := record(ctx, tenant, by, fmt.Sprintf("%s: %s seats of %s.", tenant.Name, seatChange(existing, before, subscription.Seats), subscription.Product)); err != nil {
			return err
		}

		return catalog.Publish(ctx, "m365.seats_changed", &tenant.ClientID, map[string]any{
			"tenant": payload(tenant), "subscription": subscriptionPayload(subscription), "seats_before": before,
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

func record(ctx context.Context, tenant Tenant, by *models.User, description string) error {
	entry := activity.Entry{ClientID: tenant.ClientID, Module: "m365", Description: description, URL: tenantPath(tenant)}
	if by != nil {
		entry.UserID = &by.ID
	}
	_, err := activity.Record(ctx, entry)

	return err
}

func payload(t Tenant) map[string]any {
	return map[string]any{
		"id": t.ID, "client_id": t.ClientID, "name": t.Name, "domain": t.Domain, "tenant_id": t.TenantID,
		"admin_access": t.AdminAccess, "gdap_expires_on": t.GDAPExpiresOn, "portal_visible": t.PortalVisible, "path": tenantPath(t),
	}
}

func subscriptionPayload(s Subscription) map[string]any {
	return map[string]any{
		"id": s.ID, "tenant_id": s.TenantID, "product": s.Product, "sku": s.SKU, "seats": s.Seats, "assigned": s.Assigned,
		"term": s.Term, "renews_on": s.RenewsOn, "auto_renew": s.AutoRenew, "agreement_id": s.AgreementID, "bills_as": s.BillsAs,
	}
}

func tenantPath(t Tenant) string {
	return fmt.Sprintf("/m365/%d", t.ID)
}

func dateString(d *date.Date) string {
	if d == nil {
		return ""
	}

	return d.String()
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
