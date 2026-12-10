package invoicing

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/models"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

func invoiceSummary(ctx context.Context, user *models.User, clientID int64) (core.TabSummary, error) {
	visible, err := visibleInvoices(ctx, user, viewInvoices)
	if err != nil {
		return core.TabSummary{}, err
	}
	total, err := model.Query[Invoice]().Scope(visible).WhereEq("client_id", clientID).Count(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	open, err := model.Query[Invoice]().Scope(visible).WhereEq("client_id", clientID).WhereEq("status", Open).Get(ctx)
	if err != nil {
		return core.TabSummary{}, err
	}
	today := date.Today(ctx)
	overdue := 0
	for _, invoice := range open {
		if invoice.DueOn.Before(today) {
			overdue++
		}
	}
	detail := "Nothing outstanding"
	switch {
	case overdue > 0:
		detail = fmt.Sprintf("%s, %d overdue", core.Quantity(len(open), "open invoice", "open invoices"), overdue)
	case len(open) > 0:
		detail = core.Quantity(len(open), "open invoice", "open invoices")
	}
	return core.TabSummary{Count: total, Badge: len(open), Detail: detail, Attention: overdue > 0}, nil
}
