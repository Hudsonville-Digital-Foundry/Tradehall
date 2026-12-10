package backoffice

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// lookAhead is how many days ahead the dashboard and budget look for charges.
const lookAhead = 30

// upcoming are the yearly and one-time charges still in the budget that fall within days.
func upcoming(ctx context.Context, within int) ([]Cost, error) {
	today := date.Today(ctx)

	return model.Query[Cost]().With("account").With("client").
		WhereIn("status", []any{string(Running), string(Proposed), string(Planned)}).
		WhereIn("cadence", []any{string(Yearly), string(OneTime)}).
		WhereNotNull("next_charge_on").WhereBetween("next_charge_on", today, today.AddDays(within)).
		OrderBy("next_charge_on").Get(ctx)
}

// loadDashboard is the monthly run rate against revenue, and the business's renewals coming up.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	exists, err := model.Query[Cost]().Exists(ctx)
	if err != nil || !exists {
		return nil, err
	}
	summary, err := Summarize(ctx, user)
	if err != nil {
		return nil, err
	}
	coming, err := upcoming(ctx, lookAhead)
	if err != nil {
		return nil, err
	}
	stat := dashboard.MoneyStat("Monthly costs", summary.RunRate).WithHref("/backoffice").
		WithDetail(fmt.Sprintf("%s recurring revenue", money(summary.Revenue))).AttentionIf(summary.Net.Sign() < 0)
	if len(coming) == 0 {
		return []dashboard.Widget{stat}, nil
	}
	today := date.Today(ctx)
	items := make([]dashboard.Item, 0, min(len(coming), 6))
	for _, cost := range coming[:min(len(coming), 6)] {
		title := cost.Name
		if cost.Account != nil {
			title = cost.Account.Name + ": " + cost.Name
		}
		badge := "In " + days(today.DaysUntil(*cost.NextChargeOn))
		items = append(items, dashboard.NewItem(title, money(cost.Amount), costPath(cost)).WithBadge(badge, dashboard.Attention))
	}

	return []dashboard.Widget{stat, dashboard.NewList("Business renewals", "", items).WithHref("/backoffice/costs?due=soon")}, nil
}
