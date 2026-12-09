package proposals

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// proposalResource is what grant conditions on proposal permissions can test.
var proposalResource = access.Resource{Type: "proposal", Columns: map[string]string{"client_id": "client_id", "status": "status"}}

func (*Proposals) Resources() []access.Resource {
	return []access.Resource{proposalResource}
}

func proposalRecord(proposal Proposal) access.Record {
	return access.Record{"client_id": proposal.ClientID, "status": string(proposal.Status)}
}

func visibleProposals(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Proposal]) *model.Builder[Proposal], error) {
	return access.Scope[Proposal](ctx, user, permission, proposalResource)
}

// staffProposal loads the route's proposal for staff whose grants for the permission reach it.
func staffProposal(r *web.Request, permission string) (Proposal, error) {
	proposal, err := model.Query[Proposal]().With("client").Find(r, r.PathValue("proposal"))
	if err != nil {
		return proposal, err
	}

	return proposal, access.AuthorizeRecord(r, models.CurrentUser(r), permission, proposalRecord(proposal))
}

// toolProposal loads a proposal for a tool, as not found when the caller's grants don't reach it.
func toolProposal(ctx context.Context, user *models.User, id int64, permission string) (Proposal, error) {
	proposal, err := model.Query[Proposal]().With("client").Find(ctx, id)
	if db.IsNotFound(err) {
		return proposal, tools.NotFound("proposal")
	}
	if err != nil || user == nil {
		return proposal, err
	}
	if allowed, err := access.Allows(ctx, user, permission, proposalRecord(proposal)); err != nil {
		return proposal, err
	} else if !allowed {
		return proposal, tools.NotFound("proposal")
	}

	return proposal, nil
}

// clientChoices narrows a client query to those the user may start a proposal for.
func clientChoices(ctx context.Context, user *models.User) (func(*model.Builder[models.Client]) *model.Builder[models.Client], error) {
	return access.ScopeClients(ctx, user, manageProposals)
}

// mayWriteFor says whether the user may write a proposal for the client.
func mayWriteFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.MayUseForClient(ctx, user, manageProposals, clientID)
}
