package websites

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func websiteSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleWebsites(ctx, user, ViewPermission)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Website]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	down, err := model.Query[Website]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", Down).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	detail := core.Quantity(total, "site", "sites")
	if down > 0 {
		detail += fmt.Sprintf(", %d down", down)
	}
	return core.TabSummary{Count: total, Badge: down, Detail: detail, Attention: down > 0}, nil
}
