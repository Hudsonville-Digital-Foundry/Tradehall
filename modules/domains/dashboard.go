package domains

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// renewalWindow is how far ahead the dashboard and the renewals list look.
const renewalWindow = 60

// loadDashboard is the domains expiring in the next 60 days, soonest first, flagging the ones
// that won't renew by themselves.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleDomains(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	today := date.Today(ctx)
	upcoming, err := model.Query[Domain]().Scope(visible).Scope(managed).With("client").
		WhereNotNull("expires_on").WhereNull("missing_since").
		Where("expires_on", "<=", today.AddDays(renewalWindow)).
		OrderBy("expires_on").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(upcoming) == 0 {
		return nil, nil
	}

	manual, within30 := 0, 0
	items := []dashboard.Item{}
	for _, domain := range upcoming {
		left, _ := domain.DaysLeft(today)
		renews := domain.AutoRenew != nil && *domain.AutoRenew
		if left <= 30 {
			within30++
			if !renews {
				manual++
			}
		}
		if len(items) == 5 {
			continue
		}
		detail := "Not assigned"
		if domain.Client != nil {
			detail = domain.Client.Name
		}
		detail += " · " + domain.ExpiresOn.Format("Jan 2, 2006")
		item := dashboard.NewItem(domain.Name, detail, fmt.Sprintf("/domains/%d", domain.ID))
		switch {
		case left < 0:
			item = item.WithBadge("Expired", dashboard.Attention)
		case !renews:
			item = item.WithBadge(fmt.Sprintf("%s left, renew by hand", days(left)), dashboard.Attention)
		default:
			item = item.WithBadge(fmt.Sprintf("Auto-renews in %s", days(left)), dashboard.Neutral)
		}
		items = append(items, item)
	}

	stat := dashboard.Count("Domains renewing in 30 days", int64(within30)).WithHref("/domains?view=renewals").AttentionIf(manual > 0)
	if manual > 0 {
		stat = stat.WithDetail(fmt.Sprintf("%d won't renew by themselves", manual))
	} else {
		stat = stat.WithDetail("All set to auto-renew")
	}

	return []dashboard.Widget{
		stat,
		dashboard.NewList("Domain renewals", "No domain expires in the next 60 days.", items).WithHref("/domains?view=renewals"),
	}, nil
}
