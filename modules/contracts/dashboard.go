package contracts

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard lists contracts still waiting on a client's signature, oldest first.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleContracts(ctx, user, viewContracts)
	if err != nil {
		return nil, err
	}
	waiting, err := model.Query[Contract]().Scope(visible).With("client").WhereEq("status", Sent).OrderBy("sent_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(waiting) == 0 {
		return nil, nil
	}

	now := date.Now(ctx)
	items := []dashboard.Item{}
	for _, contract := range waiting[:min(len(waiting), 5)] {
		item := dashboard.NewItem(contract.Title, fmt.Sprintf("%s · %s", contract.Client.Name, contract.Number), contractPath(contract))
		if contract.SentAt != nil && now.Sub(*contract.SentAt).Hours() > 7*24 {
			item = item.WithBadge("Over a week", dashboard.Attention)
		} else if contract.ViewedAt == nil {
			item = item.WithBadge("Not opened", dashboard.Neutral)
		}
		items = append(items, item)
	}

	return []dashboard.Widget{
		dashboard.NewList("Contracts awaiting signature", "No contract is waiting on a client.", items).WithHref("/contracts"),
	}, nil
}
