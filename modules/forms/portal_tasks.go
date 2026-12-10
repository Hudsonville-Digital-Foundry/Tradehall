package forms

import (
	"context"
	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func (*Forms) PortalTasks(ctx context.Context, user *models.User) ([]core.PortalTask, error) {
	if _, ok, err := access.PortalClient(ctx, user, portalForms); err != nil || !ok {
		return nil, err
	}
	visible, err := visibleRequests(ctx, user, portalForms)
	if err != nil {
		return nil, err
	}
	open, err := model.Query[Request]().Scope(visible).WhereEq("status", Open).OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	tasks := []core.PortalTask{}
	for _, request := range open {
		tasks = append(tasks, core.PortalTask{Action: "Fill in", Title: request.Title, Detail: "Form", Href: portalPath(request)})
	}

	return tasks, nil
}
