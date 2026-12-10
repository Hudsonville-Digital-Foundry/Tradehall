package websites

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Websites) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: findWebsites}, {Permission: ViewPermission, Find: findChanges}}
}

// findWebsites matches a website's name or address.
func findWebsites(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleWebsites(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(strings.ToLower(query))
	found, err := model.Query[Website]().Scope(visible).With("client").
		WhereGroup(func(q *model.Builder[Website]) *model.Builder[Website] {
			return q.WhereLike("name", pattern, false).OrWhereLike("url", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, website := range found {
		results = append(results, search.Result{
			Kind: "Website", Title: website.Name, Detail: search.ClientName(website.Client) + " · " + website.URL, Href: websitePath(website),
		})
	}

	return results, nil
}

// findChanges matches a change request's title.
func findChanges(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleChanges(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	found, err := model.Query[ChangeRequest]().Scope(visible).With("client").
		WhereLike("title", search.Pattern(strings.ToLower(query)), false).
		OrderByDesc("updated_at").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, change := range found {
		results = append(results, search.Result{
			Kind: "Website change", Title: change.Title, Detail: search.ClientName(change.Client) + " · " + statusWords[change.Status], Href: changePath(change),
		})
	}

	return results, nil
}
