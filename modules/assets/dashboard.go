package assets

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// lookAhead is how many days ahead the dashboard looks for warranties ending.
const lookAhead = 30

// loadDashboard is the equipment under management and the warranties ending soon.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleAssets(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	total, err := model.Query[Asset]().Scope(visible).WhereNe("status", string(Retired)).Count(ctx)
	if err != nil || total == 0 {
		return nil, err
	}
	today := date.Today(ctx)
	ending, err := model.Query[Asset]().Scope(visible).With("client").WhereNe("status", string(Retired)).
		WhereNotNull("warranty_ends_on").WhereBetween("warranty_ends_on", today, today.AddDays(lookAhead)).
		OrderBy("warranty_ends_on").Limit(6).Get(ctx)
	if err != nil {
		return nil, err
	}

	stat := dashboard.Count("Assets", int64(total)).WithHref("/assets").AttentionIf(len(ending) > 0)
	if len(ending) == 0 {
		return []dashboard.Widget{stat}, nil
	}
	stat = stat.WithDetail(fmt.Sprintf("%d %s ending within %d days", len(ending), plural(len(ending), "warranty", "warranties"), lookAhead))
	items := make([]dashboard.Item, len(ending))
	for i, asset := range ending {
		badge := "Warranty ends in " + days(today.DaysUntil(*asset.WarrantyEndsOn))
		items[i] = dashboard.NewItem(asset.Name, asset.Client.Name, assetPath(asset)).WithBadge(badge, dashboard.Attention)
	}

	return []dashboard.Widget{stat, dashboard.NewList("Warranties ending", "", items).WithHref("/assets?warranty=ending")}, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
