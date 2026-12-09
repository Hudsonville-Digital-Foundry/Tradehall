package invoicing

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is what's owed, what came in this month, and what's overdue.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	now := date.Now(ctx)
	today := date.Of(now)

	visible, err := visibleInvoices(ctx, user, viewInvoices)
	if err != nil {
		return nil, err
	}
	open, err := model.Query[Invoice]().Scope(visible).With("client").WhereEq("status", Open).OrderBy("due_on").Get(ctx)
	if err != nil {
		return nil, err
	}
	collected, err := model.Query[Payment]().WhereIn("invoice_id", model.Query[Invoice]().Scope(visible).Select("id")).Where("paid_on", ">=", date.Of(date.FirstOfMonth(now))).Sum[numeric.Decimal](ctx, "amount")
	if err != nil {
		return nil, err
	}
	monthly, err := MonthlyRevenueFor(ctx, user)
	if err != nil {
		return nil, err
	}

	outstanding, overdueTotal := numeric.FromInt(0), numeric.FromInt(0)
	overdue := []Invoice{}
	for _, invoice := range open {
		outstanding = outstanding.Add(invoice.Balance())
		if invoice.DueOn.Before(today) {
			overdue = append(overdue, invoice)
			overdueTotal = overdueTotal.Add(invoice.Balance())
		}
	}

	detail := plural(len(open), "open invoice")
	if len(overdue) > 0 {
		detail = money(overdueTotal) + " overdue"
	}

	items := []dashboard.Item{}
	for _, invoice := range overdue[:min(len(overdue), 5)] {
		items = append(items, dashboard.NewItem(
			invoice.Number+" · "+money(invoice.Balance()),
			invoice.Client.Name,
			invoicePath(invoice),
		).WithBadge(fmt.Sprintf("%dd late", invoice.DueOn.DaysUntil(today)), dashboard.Attention))
	}

	return []dashboard.Widget{
		dashboard.MoneyStat("Outstanding", outstanding).WithDetail(detail).WithHref("/invoices").AttentionIf(len(overdue) > 0),
		dashboard.MoneyStat("Collected this month", collected).WithDetail(money(monthly) + " a month recurring").WithHref("/invoices"),
		dashboard.NewList("Overdue invoices", "Every invoice is paid or not yet due.", items).WithHref("/invoices"),
	}, nil
}

func money(amount numeric.Decimal) string {
	return "$" + amount.Round(2).String()
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", count, noun)
}
