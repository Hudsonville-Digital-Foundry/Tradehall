package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// Synced is what a sync found.
type Synced struct {
	Licenses             int `json:"licenses"`
	Added                int `json:"subscriptions_added"`
	Users                int `json:"users"`
	Licensed             int `json:"licensed_users"`
	Without2SV           int `json:"licensed_users_without_2sv"`
	NotEnforced          int `json:"active_users_not_enforced"`
	SuspendedButLicensed int `json:"suspended_users_with_licenses"`
}

var errNoAdmin = errors.New("name the admin Tradehall acts as on the account's page first")

// Sync reads an account's users, their licenses, and their 2-Step Verification, acting as the
// account's named admin. Licenses assigned fill each subscription's in-use count, matched by SKU;
// a SKU with no subscription gets one, billing nothing. With seats_follow_assigned on, seats
// follow the assigned count too, and so does any agreement they bill. A failure is kept on the
// account and returned.
func Sync(ctx context.Context, customer Customer, by *models.User) (Synced, error) {
	synced, err := read(ctx, customer, by)
	now := date.Now(ctx)
	values := db.Values{"synced_at": now, "sync_error": nil, "updated_at": now}
	if customer.ConnectedAt == nil && err == nil {
		values["connected_at"] = now
	}
	if err != nil {
		values = db.Values{"sync_error": err.Error(), "updated_at": now}
	}
	if _, saveErr := db.Table("workspace_customers").WhereEq("id", customer.ID).Update(ctx, values); saveErr != nil {
		return synced, saveErr
	}

	return synced, err
}

func read(ctx context.Context, customer Customer, by *models.User) (Synced, error) {
	var synced Synced
	account, ok, err := savedAccount(ctx)
	if err != nil {
		return synced, err
	}
	if !ok {
		return synced, ErrNoAccount
	}
	if customer.AdminEmail == nil {
		return synced, errNoAdmin
	}
	bearer, err := token(ctx, account, *customer.AdminEmail)
	var refused *GoogleError
	switch {
	case errors.As(err, &refused) && refused.NotDelegated():
		return synced, fmt.Errorf("%s's Admin console doesn't allow the service account yet: under Security > Access and data control > API controls > Domain-wide delegation, add client ID %s with the scopes %s (Google said: %s)",
			customer.Domain, account.ClientID, scopeList(), refused.Message)
	case err != nil:
		return synced, err
	}

	users, err := listUsers(ctx, bearer)
	if err != nil {
		return synced, fmt.Errorf("reading users: %w", err)
	}
	googleID := ""
	for _, u := range users {
		if u.CustomerID != "" {
			googleID = u.CustomerID
			break
		}
	}
	if googleID != "" && deref(customer.GoogleID) != googleID {
		if _, err := db.Table("workspace_customers").WhereEq("id", customer.ID).Update(ctx, db.Values{"google_id": googleID}); err != nil {
			return synced, err
		}
	}
	lookup := googleID
	if lookup == "" {
		lookup = customer.Domain
	}
	assignments, err := listAssignments(ctx, bearer, lookup)
	if err != nil {
		return synced, fmt.Errorf("reading licenses: %w", err)
	}

	type sku struct {
		id, name string
		assigned int
	}
	skus := []*sku{}
	held := map[string][]string{}
	for _, a := range assignments {
		i := slices.IndexFunc(skus, func(s *sku) bool { return s.id == a.SKUID })
		if i < 0 {
			skus = append(skus, &sku{id: a.SKUID, name: a.SKUName})
			i = len(skus) - 1
		}
		skus[i].assigned++
		email := strings.ToLower(a.UserID)
		held[email] = append(held[email], productName(a.SKUID, a.SKUName))
	}
	for _, s := range skus {
		synced.Licenses++
		added, err := applySKU(ctx, customer, s.id, productName(s.id, s.name), s.assigned, by)
		if err != nil {
			return synced, err
		}
		if added {
			synced.Added++
		}
	}

	rows := []User{}
	now := date.Now(ctx)
	for _, u := range users {
		row := User{
			CustomerID: customer.ID, GoogleID: u.ID, Name: u.Name.FullName, Email: strings.ToLower(u.PrimaryEmail),
			Suspended: u.Suspended, Archived: u.Archived, Admin: u.IsAdmin, Enrolled: u.Enrolled, Enforced: u.Enforced,
			Licenses: db.NewJSON(nonNil(held[strings.ToLower(u.PrimaryEmail)])), LastLoginAt: lastLogin(u.LastLogin),
			CreatedAt: now, UpdatedAt: now,
		}
		if row.Name == "" {
			row.Name = row.Email
		}
		rows = append(rows, row)
		synced.Users++
		if row.Active() && !row.Enforced {
			synced.NotEnforced++
		}
		if row.Licensed() {
			synced.Licensed++
			if row.Active() && !row.Enrolled {
				synced.Without2SV++
			}
			if !row.Active() {
				synced.SuspendedButLicensed++
			}
		}
	}

	return synced, db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[User]().WhereEq("customer_id", customer.ID).Delete(ctx); err != nil {
			return err
		}
		for chunk := range slices.Chunk(rows, 200) {
			if err := model.CreateMany(ctx, chunk); err != nil {
				return err
			}
		}

		return nil
	})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}

	return s
}

// applySKU fills the matching subscription with the licenses Google says are assigned, or adds one.
// It says whether it added one.
func applySKU(ctx context.Context, customer Customer, skuID, name string, assigned int, by *models.User) (bool, error) {
	var match *Subscription
	for i, subscription := range customer.Subscriptions {
		if subscription.SKU != nil && strings.EqualFold(*subscription.SKU, skuID) {
			match = &customer.Subscriptions[i]
			break
		}
	}
	if match == nil {
		_, err := SaveSubscription(ctx, customer, nil, Terms{
			Product: name, SKU: &skuID, Seats: assigned, Assigned: &assigned, Plan: Flexible, AutoRenew: true, BillsAs: NotBilled,
		}, by)

		return err == nil, err
	}
	terms := termsOf(*match)
	terms.Assigned = &assigned
	if customer.SeatsFollowAssigned {
		terms.Seats = assigned
	}
	if terms.Seats == match.Seats && match.Assigned != nil && *match.Assigned == assigned {
		return false, nil
	}
	_, err := SaveSubscription(ctx, customer, match, terms, by)

	return false, err
}

// productNames are the names of the common Workspace SKUs, for when Google's own name is missing.
var productNames = map[string]string{
	"1010020027": "Google Workspace Business Starter",
	"1010020028": "Google Workspace Business Standard",
	"1010020025": "Google Workspace Business Plus",
	"1010060003": "Google Workspace Enterprise Essentials",
	"1010020029": "Google Workspace Enterprise Starter",
	"1010020026": "Google Workspace Enterprise Standard",
	"1010020020": "Google Workspace Enterprise Plus",
	"1010060001": "Google Workspace Essentials",
	"1010060005": "Google Workspace Enterprise Essentials Plus",
	"1010020030": "Google Workspace Frontline Starter",
	"1010020031": "Google Workspace Frontline Standard",
	"1010020034": "Google Workspace Frontline Plus",
}

func productName(skuID, googleName string) string {
	if googleName != "" {
		return googleName
	}
	if name, ok := productNames[skuID]; ok {
		return name
	}

	return skuID
}

// SyncAll syncs every account with a named admin and returns how many it synced and how many failed.
func SyncAll(ctx context.Context) (int, int, error) {
	customers, err := model.Query[Customer]().With("subscriptions").WhereNotNull("admin_email").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	if _, ok, err := savedAccount(ctx); err != nil || !ok {
		return 0, 0, err
	}
	failed := 0
	for _, customer := range customers {
		if _, err := Sync(ctx, customer, nil); err != nil {
			failed++
		}
	}

	return len(customers), failed, nil
}

type syncCommand struct{}

func (*syncCommand) Name() string { return "workspace:sync" }
func (*syncCommand) Description() string {
	return "Read users, licenses, and 2-Step Verification from every connected Google Workspace account"
}

func (*syncCommand) Run(ctx context.Context, out *console.Console) error {
	synced, failed, err := SyncAll(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Synced %d accounts, %d failed.", synced, failed))

	return nil
}

// usersOf is an account's users as the last sync read them.
func usersOf(ctx context.Context, customer Customer) ([]User, error) {
	return model.Query[User]().WhereEq("customer_id", customer.ID).OrderBy("name").Get(ctx)
}

// userSummary counts an account's synced users.
func userSummary(users []User) map[string]any {
	licensed, without, notEnforced, suspended, admins := 0, 0, 0, 0, 0
	for _, u := range users {
		if u.Admin {
			admins++
		}
		if u.Active() && !u.Enforced {
			notEnforced++
		}
		if !u.Licensed() {
			continue
		}
		licensed++
		if !u.Active() {
			suspended++
		} else if !u.Enrolled {
			without++
		}
	}

	return map[string]any{
		"users": len(users), "licensed": licensed, "without_2sv": without, "not_enforced": notEnforced,
		"suspended_licensed": suspended, "admins": admins,
	}
}
