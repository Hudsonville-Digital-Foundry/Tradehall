package contracts

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func contractSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleContracts(ctx, user, viewContracts)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Contract]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	sent, err := model.Query[Contract]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", Sent).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	detail := core.Quantity(total, "contract", "contracts")
	if sent > 0 {
		detail = fmt.Sprintf("%d waiting for a signature", sent)
	}
	return core.TabSummary{Count: total, Badge: sent, Detail: detail}, nil
}
