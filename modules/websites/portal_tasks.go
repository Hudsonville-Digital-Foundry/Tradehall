package websites

import (
	"context"
	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func (*Websites) PortalTasks(ctx context.Context, user *models.User) ([]core.PortalTask, error) {
	if _, ok, err := access.PortalClient(ctx, user, portalChanges); err != nil || !ok {
		return nil, err
	}
	visible, err := visibleChanges(ctx, user, portalChanges)
	if err != nil {
		return nil, err
	}
	waiting, err := model.Query[ChangeRequest]().Scope(visible).With("website").
		WhereIn("status", []any{string(Quoted), string(InReview)}).OrderByDesc("updated_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	tasks := []core.PortalTask{}
	for _, change := range waiting {
		task := core.PortalTask{Action: "Review", Title: change.Title, Detail: "Website change: a quote to answer", Href: portalChangePath(change)}
		if change.Status == InReview {
			task.Action, task.Detail = "Approve", "Website change: a preview to approve"
		}
		tasks = append(tasks, task)
	}

	return tasks, nil
}
