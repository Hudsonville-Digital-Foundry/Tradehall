package projects

import (
	"context"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func projectSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleProjects(ctx, user, viewProjects)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Project]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	active, err := model.Query[Project]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", Active).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	detail := "No active projects"
	if active > 0 {
		detail = core.Quantity(active, "active project", "active projects")
	}
	return core.TabSummary{Count: total, Badge: active, Detail: detail}, nil
}
