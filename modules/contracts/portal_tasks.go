package contracts

import (
	"context"
	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func (*Contracts) PortalTasks(ctx context.Context, user *models.User) ([]core.PortalTask, error) {
	if _, ok, err := access.PortalClient(ctx, user, portalContracts); err != nil || !ok {
		return nil, err
	}
	visible, err := access.Scope[Contract](ctx, user, portalContracts, contractResource)
	if err != nil {
		return nil, err
	}
	sent, err := model.Query[Contract]().Scope(visible).WhereEq("status", Sent).OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	tasks := []core.PortalTask{}
	for _, contract := range sent {
		tasks = append(tasks, core.PortalTask{
			Action: "Sign", Title: contract.Title, Detail: "Contract " + contract.Number, Href: portalPath(contract),
		})
	}

	return tasks, nil
}
