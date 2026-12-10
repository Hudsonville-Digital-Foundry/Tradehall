package workspace

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Workspace) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: findCustomers}}
}

// findCustomers matches an account's name or domain.
func findCustomers(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleCustomers(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(strings.ToLower(query))
	found, err := model.Query[Customer]().Scope(visible).With("client").
		WhereGroup(func(q *model.Builder[Customer]) *model.Builder[Customer] {
			return q.WhereLike("name", pattern, false).OrWhereLike("domain", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	results := []search.Result{}
	for _, customer := range found {
		results = append(results, search.Result{
			Kind: "Google Workspace account", Title: customer.Name, Detail: search.ClientName(customer.Client) + " · " + customer.Domain, Href: customerPath(customer),
		})
	}

	return results, nil
}
