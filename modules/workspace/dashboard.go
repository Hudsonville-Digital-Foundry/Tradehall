package workspace

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// lookAhead is how many days ahead the dashboard looks for renewals.
const lookAhead = 30

// loadDashboard is the seats under management, and the accounts with an annual renewal coming up,
// a failed sync, people without 2-Step Verification, or seats that don't match their agreement.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleCustomers(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	customers, err := model.Query[Customer]().Scope(visible).With("client").With("subscriptions").OrderBy("name").Get(ctx)
	if err != nil || len(customers) == 0 {
		return nil, err
	}

	today := date.Today(ctx)
	seats, unused := 0, 0
	items := []dashboard.Item{}
	add := func(customer Customer, badge string) {
		if len(items) < 6 {
			items = append(items, dashboard.NewItem(customer.Name, customer.Client.Name, customerPath(customer)).WithBadge(badge, dashboard.Attention))
		}
	}
	for _, customer := range customers {
		if customer.SyncError != nil {
			add(customer, "Google sync failed")
		}
		if users, err := usersOf(ctx, customer); err != nil {
			return nil, err
		} else if missing := userSummary(users)["without_2sv"].(int); missing > 0 {
			add(customer, fmt.Sprintf("%d licensed %s without 2-Step Verification", missing, plural(missing, "user", "users")))
		}
		for _, subscription := range customer.Subscriptions {
			seats += subscription.Seats
			if n, ok := subscription.Unused(); ok {
				unused += n
			}
			if subscription.Plan == Annual && subscription.RenewsOn != nil {
				if left := today.DaysUntil(*subscription.RenewsOn); left >= 0 && left <= lookAhead {
					add(customer, fmt.Sprintf("%s renews in %s", subscription.Product, days(left)))
				}
			}
			if b := billing(ctx, subscription); b != nil && b["matches"] != true {
				add(customer, subscription.Product+" seats don't match the agreement")
			}
		}
	}

	stat := dashboard.Count("Google Workspace seats", int64(seats)).WithHref("/workspace").AttentionIf(unused > 0).
		WithDetail(fmt.Sprintf("%d unused across %d %s", unused, len(customers), plural(len(customers), "account", "accounts")))
	if len(items) == 0 {
		return []dashboard.Widget{stat}, nil
	}

	return []dashboard.Widget{stat, dashboard.NewList("Google Workspace needing a look", "", items).WithHref("/workspace")}, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
