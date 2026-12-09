package websites

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// certWindow is how many days ahead the dashboard looks for certificates expiring.
const certWindow = 14

// loadDashboard is the websites that are down or whose certificate expires within two weeks or
// fails to verify. It shows nothing while every website is fine.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleWebsites(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	monitored, err := model.Query[Website]().Scope(visible).With("client").WhereEq("monitored", true).OrderBy("name").Get(ctx)
	if err != nil || len(monitored) == 0 {
		return nil, err
	}

	now := date.Now(ctx)
	down := 0
	items := []dashboard.Item{}
	add := func(website Website, badge string) {
		if len(items) < 5 {
			items = append(items, dashboard.NewItem(website.Name, website.Client.Name, websitePath(website)).WithBadge(badge, dashboard.Attention))
		}
	}
	for _, website := range monitored {
		if website.Status == Down {
			down++
			add(website, "Down "+since(website.DownSince, now))
		}
	}
	for _, website := range monitored {
		left, ok := website.CertDaysLeft(now)
		switch {
		case website.Status == Down || !ok:
		case website.CertError != nil:
			add(website, "Certificate problem")
		case left <= certWindow:
			add(website, fmt.Sprintf("Certificate expires in %s", days(max(left, 0))))
		}
	}

	stat := dashboard.Count("Websites down", int64(down)).WithHref("/websites?status=down").AttentionIf(down > 0).
		WithDetail(fmt.Sprintf("%d monitored", len(monitored)))
	if len(items) == 0 {
		return []dashboard.Widget{stat}, nil
	}

	return []dashboard.Widget{stat, dashboard.NewList("Websites needing a look", "", items).WithHref("/websites")}, nil
}

func since(t *time.Time, now time.Time) string {
	if t == nil {
		return ""
	}

	return "for " + duration(now.Sub(*t))
}
