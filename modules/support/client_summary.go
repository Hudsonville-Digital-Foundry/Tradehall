package support

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func ticketSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleTickets(ctx, user, viewTickets)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Ticket]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	open, err := model.Query[Ticket]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", StatusOpen).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	waiting, err := model.Query[Ticket]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", StatusWaiting).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	summary := core.TabSummary{Count: total, Badge: open, Attention: open > 0, Detail: "Nothing open"}
	switch {
	case open > 0 && waiting > 0:
		summary.Detail = fmt.Sprintf("%d open, %d waiting on the client", open, waiting)
	case open > 0:
		summary.Detail = fmt.Sprintf("%d open", open)
	case waiting > 0:
		summary.Detail = fmt.Sprintf("%d waiting on the client", waiting)
	}
	return summary, nil
}
