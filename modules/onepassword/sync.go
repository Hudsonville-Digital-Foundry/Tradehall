package onepassword

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// Synced is what a sync found.
type Synced struct {
	Active    int `json:"active_users"`
	Suspended int `json:"suspended_users"`
	Seats     int `json:"seats"`
	// Billed says the agreement's count was changed to match the seats.
	Billed bool `json:"agreement_updated"`
}

var errNotConnectable = errors.New("enter the account ID, the OAuth application's client ID, and its client secret on the account first")

var errTeams = errors.New("1Password Teams doesn't include the Users API; only Business and Enterprise accounts can sync, so enter seats by hand")

// Sync reads who has access to the account, read-only. Active users fill the in-use count; with
// seats_follow_active on, seats follow it too, and so does any agreement they bill. A failure is
// kept on the account and returned.
func Sync(ctx context.Context, account Account, by *models.User) (Synced, error) {
	synced, err := read(ctx, account, by)
	now := date.Now(ctx)
	values := db.Values{"synced_at": now, "sync_error": nil, "updated_at": now}
	if account.ConnectedAt == nil && err == nil {
		values["connected_at"] = now
	}
	if err != nil {
		values = db.Values{"sync_error": err.Error(), "updated_at": now}
	}
	if _, saveErr := db.Table("onepassword_accounts").WhereEq("id", account.ID).Update(ctx, values); saveErr != nil {
		return synced, saveErr
	}

	return synced, err
}

func read(ctx context.Context, account Account, by *models.User) (Synced, error) {
	synced := Synced{Seats: account.Seats}
	if account.Plan == Teams {
		return synced, errTeams
	}
	if !account.CanSync() {
		return synced, errNotConnectable
	}
	bearer, err := token(ctx, account)
	if err != nil {
		return synced, err
	}
	found, err := listUsers(ctx, account, bearer)
	if err != nil {
		return synced, err
	}

	now := date.Now(ctx)
	rows := []User{}
	for _, u := range found {
		if u.State != "ACTIVE" && u.State != "SUSPENDED" {
			continue
		}
		row := User{
			AccountID: account.ID, UUID: u.ID, Name: strings.TrimSpace(u.DisplayName), Email: strings.ToLower(u.Email),
			Suspended: u.State == "SUSPENDED", JoinedAt: joined(u.CreateTime), CreatedAt: now, UpdatedAt: now,
		}
		if row.Name == "" {
			row.Name = row.Email
		}
		rows = append(rows, row)
		if row.Suspended {
			synced.Suspended++
		} else {
			synced.Active++
		}
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[User]().WhereEq("account_id", account.ID).Delete(ctx); err != nil {
			return err
		}
		for chunk := range slices.Chunk(rows, 200) {
			if err := model.CreateMany(ctx, chunk); err != nil {
				return err
			}
		}
		values := db.Values{"active_users": synced.Active, "suspended_users": synced.Suspended}
		if account.SeatsFollowActive {
			values["seats"] = synced.Active
		}
		if _, err := db.Table("onepassword_accounts").WhereEq("id", account.ID).Update(ctx, values); err != nil {
			return err
		}
		if !account.SeatsFollowActive || synced.Active == account.Seats {
			return nil
		}
		updated, err := findAccount(ctx, account.ID)
		if err != nil {
			return err
		}
		synced.Seats = updated.Seats
		if synced.Billed, err = bill(ctx, updated, by); err != nil {
			return err
		}

		return seatsChanged(ctx, updated, account.Seats, by)
	})

	return synced, err
}

func joined(value string) *time.Time {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}

	return &at
}

// SyncAll syncs every account that has its connection details and returns how many it synced and
// how many failed.
func SyncAll(ctx context.Context) (int, int, error) {
	accounts, err := model.Query[Account]().WhereNotNull("account_uuid").WhereNotNull("oauth_client_id").
		WhereNotNull("client_secret").Where("plan", "!=", string(Teams)).OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	failed := 0
	for _, account := range accounts {
		if _, err := Sync(ctx, account, nil); err != nil {
			failed++
		}
	}

	return len(accounts), failed, nil
}

type syncCommand struct{}

func (*syncCommand) Name() string { return "onepassword:sync" }
func (*syncCommand) Description() string {
	return "Read who has access to every connected 1Password account"
}

func (*syncCommand) Run(ctx context.Context, out *console.Console) error {
	synced, failed, err := SyncAll(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Synced %d accounts, %d failed.", synced, failed))

	return nil
}

// usersOf is an account's users as the last sync read them, active ones first.
func usersOf(ctx context.Context, account Account) ([]User, error) {
	return model.Query[User]().WhereEq("account_id", account.ID).OrderBy("suspended").OrderBy("name").Get(ctx)
}
