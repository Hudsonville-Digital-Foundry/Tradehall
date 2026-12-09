package agreements

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/billing"
	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard shows monthly agreement revenue and the clients past their included hours.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	active, err := activeAgreements(ctx, user)
	if err != nil || len(active) == 0 {
		return nil, err
	}
	monthly, err := MonthlyRevenue(ctx, user)
	if err != nil {
		return nil, err
	}

	items := []dashboard.Item{}
	for _, agreement := range active {
		unbilled, err := billing.Unbilled(ctx, agreement.ClientID)
		if err != nil {
			return nil, err
		}
		usage := usageOf(unbilled, agreement.IncludedHours)
		if usage.Over.Sign() <= 0 || len(items) == 5 {
			continue
		}
		items = append(items, dashboard.NewItem(agreement.Client.Name, agreement.Name, fmt.Sprintf("/agreements/%d", agreement.ID)).
			WithBadge(fmt.Sprintf("%s of %s", trim(usage.Hours), hours(agreement.IncludedHours)), dashboard.Attention))
	}

	return []dashboard.Widget{
		dashboard.MoneyStat("Agreements a month", monthly).
			WithDetail(fmt.Sprintf("%d active agreements", len(active))).
			WithHref("/agreements"),
		dashboard.NewList("Over included hours", "Every client is within their plan's hours this month.", items).WithHref("/agreements"),
	}, nil
}

// activeAgreements are the agreements the user may see that are billing today, with their clients and add-ons.
func activeAgreements(ctx context.Context, user *models.User) ([]Agreement, error) {
	visible, err := visibleAgreements(ctx, user, viewAgreements)
	if err != nil {
		return nil, err
	}
	found, err := model.Query[Agreement]().Scope(visible).With("client").With("lines").WhereNotNull("next_bill_on").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	today := date.Today(ctx)
	active := []Agreement{}
	for _, agreement := range found {
		if agreement.IsActive(today) {
			active = append(active, agreement)
		}
	}

	return active, nil
}
