package onepassword

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is the seats under management, and the accounts with a failed sync, seats nobody
// uses, or seats that don't match their agreement.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleAccounts(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	accounts, err := model.Query[Account]().Scope(visible).With("client").OrderBy("name").Get(ctx)
	if err != nil || len(accounts) == 0 {
		return nil, err
	}

	seats, unused := 0, 0
	items := []dashboard.Item{}
	add := func(account Account, badge string) {
		if len(items) < 6 {
			items = append(items, dashboard.NewItem(account.Name, account.Client.Name, accountPath(account)).WithBadge(badge, dashboard.Attention))
		}
	}
	for _, account := range accounts {
		seats += account.Seats
		if account.SyncError != nil {
			add(account, "1Password sync failed")
		}
		if n, ok := account.Unused(); ok && n > 0 {
			unused += n
			add(account, fmt.Sprintf("%d unused 1Password %s", n, plural(n, "seat", "seats")))
		}
		if b := billing(ctx, account); b != nil && b["matches"] != true {
			add(account, "1Password seats don't match the agreement")
		}
	}

	stat := dashboard.Count("1Password seats", int64(seats)).WithHref("/1password").AttentionIf(unused > 0).
		WithDetail(fmt.Sprintf("%d unused across %d %s", unused, len(accounts), plural(len(accounts), "account", "accounts")))
	if len(items) == 0 {
		return []dashboard.Widget{stat}, nil
	}

	return []dashboard.Widget{stat, dashboard.NewList("1Password needing a look", "", items).WithHref("/1password")}, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
