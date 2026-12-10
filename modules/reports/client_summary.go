package reports

import (
	"context"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func reportSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleReports(ctx, user, ViewPermission)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Report]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	return core.TabSummary{Count: total, Detail: core.Quantity(total, "report", "reports")}, nil
}
