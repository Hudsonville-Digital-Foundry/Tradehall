package assets

import (
	"context"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Assets) Search() []search.Source {
	return []search.Source{{Permission: ViewPermission, Find: findAssets}}
}

// findAssets matches an asset's name, serial, model, or who it's assigned to.
func findAssets(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleAssets(ctx, user, ViewPermission)
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(strings.ToLower(query))
	found, err := model.Query[Asset]().Scope(visible).With("client").
		WhereGroup(func(q *model.Builder[Asset]) *model.Builder[Asset] {
			return q.WhereLike("name", pattern, false).OrWhereLike("serial", pattern, false).
				OrWhereLike("model", pattern, false).OrWhereLike("assigned_to", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}
	results := []search.Result{}
	for _, asset := range found {
		detail := search.ClientName(asset.Client)
		if asset.Serial != nil {
			detail += " · " + *asset.Serial
		}
		results = append(results, search.Result{Kind: "Asset", Title: asset.Name, Detail: detail, Href: assetPath(asset)})
	}

	return results, nil
}
