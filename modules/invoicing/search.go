package invoicing

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Invoicing) Search() []search.Source {
	return []search.Source{
		{Permission: viewInvoices, Find: findInvoices},
		{Permission: viewInvoices, Find: findQuotes},
	}
}

func findInvoices(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleInvoices(ctx, user, viewInvoices)
	if err != nil {
		return nil, err
	}
	invoices, err := model.Query[Invoice]().Scope(visible).With("client").
		WhereLike("number", search.Pattern(query), false).
		OrderByDesc("id").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, invoice := range invoices {
		results = append(results, search.Result{
			Kind:   "Invoice",
			Title:  invoice.Number,
			Detail: search.ClientName(invoice.Client) + " · " + money(invoice.Total),
			Href:   fmt.Sprintf("/invoices/%d", invoice.ID),
		})
	}

	return results, nil
}

func findQuotes(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleQuotes(ctx, user, viewInvoices)
	if err != nil {
		return nil, err
	}
	quotes, err := model.Query[Quote]().Scope(visible).With("client").
		WhereLike("number", search.Pattern(query), false).
		OrderByDesc("id").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, quote := range quotes {
		results = append(results, search.Result{
			Kind:   "Quote",
			Title:  quote.Number,
			Detail: search.ClientName(quote.Client) + " · " + money(quote.Total),
			Href:   fmt.Sprintf("/quotes/%d", quote.ID),
		})
	}

	return results, nil
}
