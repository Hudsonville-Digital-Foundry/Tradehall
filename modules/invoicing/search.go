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

func findInvoices(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	invoices, err := model.Query[Invoice]().With("client").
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

func findQuotes(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	quotes, err := model.Query[Quote]().With("client").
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
