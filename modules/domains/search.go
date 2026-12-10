package domains

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Domains) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: findDomains}}
}

// findDomains matches a domain's name.
func findDomains(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleDomains(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	found, err := model.Query[Domain]().Scope(visible).With("client").
		WhereLike("name", search.Pattern(strings.ToLower(query)), false).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, domain := range found {
		detail := "Not assigned"
		if domain.Client != nil {
			detail = search.ClientName(domain.Client)
		}
		if domain.ExpiresOn != nil {
			detail += " · expires " + domain.ExpiresOn.Format("Jan 2, 2006")
		}
		if domain.ExcludedAt != nil {
			detail += " · excluded"
		}
		results = append(results, search.Result{Kind: "Domain", Title: domain.Name, Detail: detail, Href: fmt.Sprintf("/domains/%d", domain.ID)})
	}

	return results, nil
}
