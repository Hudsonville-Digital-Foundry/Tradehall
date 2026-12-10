package m365

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*M365) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: findTenants}}
}

// findTenants matches a tenant's name or domain.
func findTenants(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleTenants(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(strings.ToLower(query))
	found, err := model.Query[Tenant]().Scope(visible).With("client").
		WhereGroup(func(q *model.Builder[Tenant]) *model.Builder[Tenant] {
			return q.WhereLike("name", pattern, false).OrWhereLike("domain", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	results := []search.Result{}
	for _, tenant := range found {
		results = append(results, search.Result{
			Kind: "Microsoft 365 tenant", Title: tenant.Name, Detail: search.ClientName(tenant.Client) + " · " + tenant.Domain, Href: tenantPath(tenant),
		})
	}

	return results, nil
}
