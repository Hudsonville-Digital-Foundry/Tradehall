package onepassword

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*OnePassword) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: findAccounts}}
}

// findAccounts matches an account's name or sign-in address.
func findAccounts(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleAccounts(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(strings.ToLower(query))
	found, err := model.Query[Account]().Scope(visible).With("client").
		WhereGroup(func(q *model.Builder[Account]) *model.Builder[Account] {
			return q.WhereLike("name", pattern, false).OrWhereLike("sign_in_address", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	results := []search.Result{}
	for _, account := range found {
		results = append(results, search.Result{
			Kind: "1Password account", Title: account.Name, Detail: search.ClientName(account.Client), Href: accountPath(account),
		})
	}

	return results, nil
}
