package forms

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func requestSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleRequests(ctx, user, viewRequests)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Request]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	open, err := model.Query[Request]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", Open).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	detail := core.Quantity(total, "form", "forms") + " sent"
	if open > 0 {
		detail = fmt.Sprintf("%d waiting on the client", open)
	}
	return core.TabSummary{Count: total, Badge: open, Detail: detail}, nil
}
