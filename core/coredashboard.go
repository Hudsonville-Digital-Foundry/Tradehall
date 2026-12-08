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

func unbilledWork(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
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

	stat := dashboard.MoneyStat("Unbilled work", total).WithDetail(detail)
	// Only staff who can write invoices get a link to the new invoice page.
	canInvoice, err := user.Can(ctx, "invoicing.invoices.manage")
	if err != nil {
		return nil, err
	}
	if canInvoice {
		stat = stat.WithHref("/invoices/create")
	}

	return []dashboard.Widget{stat}, nil
}
