package agreements

import (
	"context"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

func agreementSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleAgreements(ctx, user, viewAgreements)
	if err != nil {
		return core.TabSummary{}, err
	}
	found, err := model.Query[Agreement]().Scope(visible).WhereEq("client_id", clientID).Get(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	today := date.Today(ctx)
	active := 0
	for _, agreement := range found {
		if agreement.EndsOn == nil || !agreement.EndsOn.Before(today) {
			active++
		}
	}
	detail := "No active agreement"
	if active > 0 {
		detail = core.Quantity(active, "active agreement", "active agreements")
	}
	return core.TabSummary{Count: len(found), Detail: detail}, nil
}
