package projects

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Projects) Search() []search.Source {
	return []search.Source{{Permission: viewProjects, Find: findProjects}}
}

func findProjects(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	projects, err := model.Query[Project]().With("client").
		WhereLike("name", search.Pattern(query), false).
		OrderByDesc("updated_at").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, project := range projects {
		results = append(results, search.Result{
			Kind:   "Project",
			Title:  project.Name,
			Detail: search.ClientName(project.Client),
			Href:   fmt.Sprintf("/projects/%d", project.ID),
		})
	}

	return results, nil
}
