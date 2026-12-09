package forms

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Forms) Search() []search.Source {
	return []search.Source{{Permission: viewRequests, Find: findRequests}}
}

func findRequests(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleRequests(ctx, user, viewRequests)
	if err != nil {
		return nil, err
	}
	requests, err := model.Query[Request]().Scope(visible).With("client").
		WhereLike("title", search.Pattern(query), false).
		OrderByDesc("updated_at").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, request := range requests {
		results = append(results, search.Result{
			Kind:   "Form",
			Title:  request.Title,
			Detail: search.ClientName(request.Client),
			Href:   fmt.Sprintf("/form-requests/%d", request.ID),
		})
	}

	return results, nil
}
