package m365

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// lookAhead is how many days ahead the dashboard looks for renewals and GDAP end dates.
const lookAhead = 30

// loadDashboard is the seats under management, and the tenants with a committed renewal or a GDAP
// end date coming up, or seats that don't match their agreement.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleTenants(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	tenants, err := model.Query[Tenant]().Scope(visible).With("client").With("subscriptions").OrderBy("name").Get(ctx)
	if err != nil || len(tenants) == 0 {
		return nil, err
	}

	today := date.Today(ctx)
	seats, unused := 0, 0
	items := []dashboard.Item{}
	add := func(tenant Tenant, badge string) {
		if len(items) < 6 {
			items = append(items, dashboard.NewItem(tenant.Name, tenant.Client.Name, tenantPath(tenant)).WithBadge(badge, dashboard.Attention))
		}
	}
	for _, tenant := range tenants {
		if tenant.AdminAccess == GDAP && tenant.GDAPExpiresOn != nil {
			if left := today.DaysUntil(*tenant.GDAPExpiresOn); left < 0 {
				add(tenant, "GDAP ended")
			} else if left <= lookAhead {
				add(tenant, "GDAP ends in "+days(left))
			}
		}
		if tenant.GraphError != nil {
			add(tenant, "Microsoft sync failed")
		}
		if users, err := usersOf(ctx, tenant); err != nil {
			return nil, err
		} else if missing := userSummary(users)["without_mfa"].(int); missing > 0 {
			add(tenant, fmt.Sprintf("%d licensed %s without MFA", missing, plural(missing, "user", "users")))
		}
		for _, subscription := range tenant.Subscriptions {
			seats += subscription.Seats
			if n, ok := subscription.Unused(); ok {
				unused += n
			}
			if subscription.Term != Monthly && subscription.RenewsOn != nil {
				if left := today.DaysUntil(*subscription.RenewsOn); left >= 0 && left <= lookAhead {
					add(tenant, fmt.Sprintf("%s renews in %s", subscription.Product, days(left)))
				}
			}
			if b := billing(ctx, subscription); b != nil && b["matches"] != true {
				add(tenant, subscription.Product+" seats don't match the agreement")
			}
		}
	}

	stat := dashboard.Count("Microsoft 365 seats", int64(seats)).WithHref("/m365").AttentionIf(unused > 0).
		WithDetail(fmt.Sprintf("%d unused across %d tenants", unused, len(tenants)))
	if len(items) == 0 {
		return []dashboard.Widget{stat}, nil
	}

	return []dashboard.Widget{stat, dashboard.NewList("Microsoft 365 needing a look", "", items).WithHref("/m365")}, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
