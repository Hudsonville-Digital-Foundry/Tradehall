package proposals

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func proposalSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleProposals(ctx, user, viewProposals)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Proposal]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	sent, err := model.Query[Proposal]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", Sent).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	detail := core.Quantity(total, "proposal", "proposals")
	if sent > 0 {
		detail = fmt.Sprintf("%d waiting on the client", sent)
	}
	return core.TabSummary{Count: total, Badge: sent, Detail: detail}, nil
}
