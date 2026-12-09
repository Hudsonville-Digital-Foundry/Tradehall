package forms

import (
	"context"

	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is the forms clients sent back most recently, and how many are still out.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleRequests(ctx, user, viewRequests)
	if err != nil {
		return nil, err
	}
	submitted, err := model.Query[Request]().Scope(visible).With("client").WhereEq("status", Submitted).OrderByDesc("submitted_at").Limit(5).Get(ctx)
	if err != nil {
		return nil, err
	}
	waiting, err := model.Query[Request]().Scope(visible).WhereEq("status", Open).WhereNotNull("requested_by").Count(ctx)
	if err != nil {
		return nil, err
	}
	if len(submitted) == 0 && waiting == 0 {
		return nil, nil
	}

	items := []dashboard.Item{}
	for _, request := range submitted {
		items = append(items, dashboard.NewItem(request.Title, request.Client.Name, requestPath(request)))
	}

	return []dashboard.Widget{
		dashboard.NewList("Forms sent back", "No answers yet.", items).WithHref("/forms?status=submitted"),
		dashboard.Count("Forms waiting on clients", int64(waiting)).WithDetail("Sent and not yet submitted").WithHref("/forms?status=open"),
	}, nil
}
