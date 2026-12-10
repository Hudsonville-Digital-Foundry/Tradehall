package backoffice

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/catalog"
)

// AccountDetails are what staff enter about a vendor account.
type AccountDetails struct {
	Name       string
	URL        *string
	LoginEmail *string
	TwoFactor  *string
	PaidWith   *string
	Notes      *string
}

func (d AccountDetails) values() db.Values {
	return db.Values{
		"name": strings.TrimSpace(d.Name), "url": blankNil(d.URL), "login_email": blankNil(d.LoginEmail),
		"two_factor": blankNil(d.TwoFactor), "paid_with": blankNil(d.PaidWith), "notes": blankNil(d.Notes),
	}
}

func accountDetailsOf(a Account) AccountDetails {
	return AccountDetails{Name: a.Name, URL: a.URL, LoginEmail: a.LoginEmail, TwoFactor: a.TwoFactor, PaidWith: a.PaidWith, Notes: a.Notes}
}

// AddAccount records a vendor the business has an account with.
func AddAccount(ctx context.Context, details AccountDetails) (Account, error) {
	values := details.values()
	now := date.Now(ctx)
	values["created_at"], values["updated_at"] = now, now
	id, err := db.Table("backoffice_accounts").InsertGetID(ctx, values)
	if err != nil {
		return Account{}, err
	}

	return findAccount(ctx, id)
}

// ChangeAccount saves an account's new details.
func ChangeAccount(ctx context.Context, account Account, details AccountDetails) (Account, error) {
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	if _, err := db.Table("backoffice_accounts").WhereEq("id", account.ID).Update(ctx, values); err != nil {
		return account, err
	}

	return findAccount(ctx, account.ID)
}

// RemoveAccount deletes an account. Its costs stay, without an account.
func RemoveAccount(ctx context.Context, account Account) error {
	account.Costs = nil
	return model.Delete(ctx, &account)
}

// CostDetails are what staff enter about a cost.
type CostDetails struct {
	AccountID    *int64
	Name         string
	Category     string
	Amount       numeric.Decimal
	Cadence      Cadence
	Status       Status
	Kind         Kind
	ClientID     *int64
	StartsOn     *date.Date
	NextChargeOn *date.Date
	Notes        *string
}

func (d CostDetails) values() db.Values {
	category := strings.ToLower(strings.TrimSpace(d.Category))
	if !slices.Contains(categories, category) {
		category = "other"
	}
	cadence, status, kind := d.Cadence, d.Status, d.Kind
	if !slices.Contains(cadences, string(cadence)) {
		cadence = Monthly
	}
	if !slices.Contains(statuses, string(status)) {
		status = Running
	}
	if !slices.Contains(costKinds, string(kind)) {
		kind = Overhead
	}
	clientID := d.ClientID
	if clientID != nil && *clientID == 0 {
		clientID = nil
	}
	accountID := d.AccountID
	if accountID != nil && *accountID == 0 {
		accountID = nil
	}

	return db.Values{
		"account_id": accountID, "name": strings.TrimSpace(d.Name), "category": category, "amount": d.Amount.Round(2),
		"cadence": string(cadence), "status": string(status), "kind": string(kind), "client_id": clientID,
		"starts_on": d.StartsOn, "next_charge_on": d.NextChargeOn, "notes": blankNil(d.Notes),
	}
}

func costDetailsOf(c Cost) CostDetails {
	return CostDetails{
		AccountID: c.AccountID, Name: c.Name, Category: c.Category, Amount: c.Amount, Cadence: c.Cadence, Status: c.Status,
		Kind: c.Kind, ClientID: c.ClientID, StartsOn: c.StartsOn, NextChargeOn: c.NextChargeOn, Notes: c.Notes,
	}
}

// AddCost records something the business pays for.
func AddCost(ctx context.Context, details CostDetails) (Cost, error) {
	values := details.values()
	now := date.Now(ctx)
	values["created_at"], values["updated_at"] = now, now
	id, err := db.Table("backoffice_costs").InsertGetID(ctx, values)
	if err != nil {
		return Cost{}, err
	}
	cost, err := findCost(ctx, id)
	if err != nil {
		return cost, err
	}

	return cost, catalog.Publish(ctx, "backoffice.cost_added", nil, map[string]any{"cost": payload(cost)})
}

// ChangeCost saves a cost's new details. A new charge date starts its reminders over.
func ChangeCost(ctx context.Context, cost Cost, details CostDetails) (Cost, error) {
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	if dateString(details.NextChargeOn) != dateString(cost.NextChargeOn) {
		values["reminder"] = nil
	}
	if _, err := db.Table("backoffice_costs").WhereEq("id", cost.ID).Update(ctx, values); err != nil {
		return cost, err
	}

	return findCost(ctx, cost.ID)
}

// RemoveCost deletes a cost. Setting its status to Cut keeps it on record instead.
func RemoveCost(ctx context.Context, cost Cost) error {
	cost.Account, cost.Client = nil, nil
	return model.Delete(ctx, &cost)
}

func findAccount(ctx context.Context, id any) (Account, error) {
	return model.Query[Account]().Find(ctx, id)
}

func findCost(ctx context.Context, id any) (Cost, error) {
	return model.Query[Cost]().With("account").With("client").Find(ctx, id)
}

func payload(c Cost) map[string]any {
	row := map[string]any{
		"id": c.ID, "account_id": c.AccountID, "account": nil, "name": c.Name, "category": c.Category, "amount": c.Amount,
		"cadence": c.Cadence, "status": c.Status, "kind": c.Kind, "client_id": c.ClientID, "client": nil,
		"starts_on": c.StartsOn, "next_charge_on": c.NextChargeOn, "monthly_amount": c.MonthlyAmount().Round(2), "path": costPath(c),
	}
	if c.Account != nil {
		row["account"] = c.Account.Name
	}
	if c.Client != nil {
		row["client"] = c.Client.Name
	}

	return row
}

func costPath(c Cost) string {
	return fmt.Sprintf("/backoffice/costs/%d/edit", c.ID)
}

func accountPath(a Account) string {
	return fmt.Sprintf("/backoffice/accounts/%d", a.ID)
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

func money(amount numeric.Decimal) string {
	return "$" + amount.Round(2).String()
}

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
