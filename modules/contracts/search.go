package contracts

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Contracts) Search() []search.Source {
	return []search.Source{{Permission: viewContracts, Find: findContracts}}
}

// findContracts matches a contract's number or title.
func findContracts(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	pattern := search.Pattern(query)
	found, err := model.Query[Contract]().With("client").
		WhereGroup(func(q *model.Builder[Contract]) *model.Builder[Contract] {
			return q.WhereLike("number", pattern, false).OrWhereLike("title", pattern, false)
		}).
		OrderByDesc("id").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, record := range found {
		results = append(results, search.Result{
			Kind:   "Contract",
			Title:  record.Title,
			Detail: record.Number + " · " + search.ClientName(record.Client),
			Href:   fmt.Sprintf("/contracts/%d", record.ID),
		})
	}

	return results, nil
}
