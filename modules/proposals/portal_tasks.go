package proposals

import (
	"context"
	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"

	"go.laravel.com/model"
)

func (*Proposals) PortalTasks(ctx context.Context, user *models.User) ([]core.PortalTask, error) {
	if _, ok, err := access.PortalClient(ctx, user, portalProposals); err != nil || !ok {
		return nil, err
	}
	visible, err := access.Scope[Proposal](ctx, user, portalProposals, proposalResource)
	if err != nil {
		return nil, err
	}
	sent, err := model.Query[Proposal]().Scope(visible).WhereEq("status", Sent).OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	tasks := []core.PortalTask{}
	for _, proposal := range sent {
		tasks = append(tasks, core.PortalTask{
			Action: "Review", Title: proposal.Title, Detail: "Proposal " + proposal.Number, Href: portalPath(proposal),
		})
	}

	return tasks, nil
}
