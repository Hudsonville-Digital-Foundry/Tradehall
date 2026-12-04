package core

import (
	"context"
	"fmt"

	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

func coreDashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 25, Permission: "clients.view", Load: unbilledWork}}
}

func unbilledWork(ctx context.Context, _ *models.User) ([]dashboard.Widget, error) {
	items, err := model.Query[models.BillableItem]().WhereNull("billed_at").Get(ctx)
	if err != nil {
		return nil, err
	}

	total := numeric.FromInt(0)
	clients := map[int64]bool{}
	for _, item := range items {
		total = total.Add(item.Amount())
		clients[item.ClientID] = true
	}

	detail := fmt.Sprintf("For %d clients", len(clients))
	switch len(clients) {
	case 0:
		detail = "Nothing waiting to bill"
	case 1:
		detail = "For 1 client"
	}

	return []dashboard.Widget{
		dashboard.MoneyStat("Unbilled work", total).WithDetail(detail).WithHref("/invoices/create"),
	}, nil
}
