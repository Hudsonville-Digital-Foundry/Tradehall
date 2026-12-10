package assessments

import (
	"context"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func checkupSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleAssessments(ctx, user, viewAssessments)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Assessment]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	going, err := model.Query[Assessment]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", InProgress).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	detail := core.Quantity(total, "checkup", "checkups")
	if going > 0 {
		detail = core.Quantity(going, "checkup", "checkups") + " in progress"
	}
	return core.TabSummary{Count: total, Badge: going, Detail: detail}, nil
}
