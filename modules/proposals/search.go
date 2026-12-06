package proposals

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Proposals) Search() []search.Source {
	return []search.Source{{Permission: viewProposals, Find: findProposals}}
}

// findProposals matches a proposal's number or title.
func findProposals(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	pattern := search.Pattern(query)
	found, err := model.Query[Proposal]().With("client").
		WhereGroup(func(q *model.Builder[Proposal]) *model.Builder[Proposal] {
			return q.WhereLike("number", pattern, false).OrWhereLike("title", pattern, false)
		}).
		OrderByDesc("id").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, record := range found {
		results = append(results, search.Result{
			Kind:   "Proposal",
			Title:  record.Title,
			Detail: record.Number + " · " + search.ClientName(record.Client),
			Href:   fmt.Sprintf("/proposals/%d", record.ID),
		})
	}

	return results, nil
}
