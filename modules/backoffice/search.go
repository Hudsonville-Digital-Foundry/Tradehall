package backoffice

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Backoffice) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: find}}
}

// find matches the business's own accounts and costs by name.
func find(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	pattern := search.Pattern(strings.ToLower(query))
	accounts, err := model.Query[Account]().WhereLike("name", pattern, false).OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	results := []search.Result{}
	for _, account := range accounts {
		detail := "Business account"
		if account.LoginEmail != nil {
			detail += " · " + *account.LoginEmail
		}
		results = append(results, search.Result{Kind: "Account", Title: account.Name, Detail: detail, Href: accountPath(account)})
	}
	costs, err := model.Query[Cost]().With("account").WhereLike("name", pattern, false).OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, cost := range costs {
		detail := money(cost.Amount) + " " + cadenceWords[cost.Cadence]
		if cost.Account != nil {
			detail = cost.Account.Name + " · " + detail
		}
		results = append(results, search.Result{Kind: "Cost", Title: cost.Name, Detail: detail, Href: costPath(cost)})
	}

	return results, nil
}

var cadenceWords = map[Cadence]string{Monthly: "a month", Yearly: "a year", OneTime: "once"}
