package invoicing

import (
	"context"
	"fmt"
	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

func (*Invoicing) PortalTasks(ctx context.Context, user *models.User) ([]core.PortalTask, error) {
	tasks := []core.PortalTask{}
	if _, ok, err := access.PortalClient(ctx, user, PortalInvoices); err != nil || !ok {
		return tasks, err
	}
	visible, err := access.Scope[Invoice](ctx, user, PortalInvoices, invoiceResource)
	if err != nil {
		return nil, err
	}
	open, err := model.Query[Invoice]().Scope(visible).WhereEq("status", Open).OrderBy("due_on").Get(ctx)
	if err != nil {
		return nil, err
	}
	today := date.Today(ctx)
	for _, invoice := range open {
		detail := "Due " + invoice.DueOn.Format("Jan 2")
		if invoice.DueOn.Before(today) {
			detail = "Was due " + invoice.DueOn.Format("Jan 2")
		}
		tasks = append(tasks, core.PortalTask{
			Action: "Pay", Title: "Invoice " + invoice.Number + ", " + money(invoice.Balance()), Detail: detail,
			Href: fmt.Sprintf("/portal/invoices/%d", invoice.ID), Urgent: invoice.DueOn.Before(today),
		})
	}
	if _, ok, err := access.PortalClient(ctx, user, portalQuotes); err != nil || !ok {
		return tasks, err
	}
	quotesVisible, err := access.Scope[Quote](ctx, user, portalQuotes, quoteResource)
	if err != nil {
		return nil, err
	}
	quotes, err := model.Query[Quote]().Scope(quotesVisible).WhereEq("status", Sent).WhereNull("answer_url").
		Where("expires_on", ">=", today).OrderBy("expires_on").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, quote := range quotes {
		tasks = append(tasks, core.PortalTask{
			Action: "Review", Title: "Quote " + quote.Number + ", " + money(quote.Total),
			Detail: "Valid until " + quote.ExpiresOn.Format("Jan 2"), Href: portalQuotePath(quote),
		})
	}

	return tasks, nil
}
