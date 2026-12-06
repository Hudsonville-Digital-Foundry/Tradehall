package automations

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is drafts waiting for review and automations Tradehall paused.
func loadDashboard(ctx context.Context, _ *models.User) ([]dashboard.Widget, error) {
	ready, err := model.Query[Draft]().WhereEq("status", Ready).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	paused, err := model.Query[Automation]().WhereEq("status", Paused).WhereNotNull("paused_reason").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(ready) == 0 && len(paused) == 0 {
		return nil, nil
	}

	items := []dashboard.Item{}
	for _, automation := range paused {
		items = append(items, dashboard.NewItem(automation.Name, "Paused after repeated failures",
			fmt.Sprintf("/automations/%d", automation.ID)).WithBadge("Paused", dashboard.Attention))
	}
	for _, draft := range ready {
		name := "Draft automation"
		if draft.Name != nil {
			name = *draft.Name
		}
		items = append(items, dashboard.NewItem(name, "Drafted by an agent, waiting for your review",
			fmt.Sprintf("/automation-drafts/%d", draft.ID)).WithBadge("Review", dashboard.Attention))
	}
	if len(items) > 5 {
		items = items[:5]
	}

	return []dashboard.Widget{dashboard.NewList("Automations", "", items).WithHref("/automations")}, nil
}
