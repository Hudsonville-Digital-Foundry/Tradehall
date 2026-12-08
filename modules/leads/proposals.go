package leads

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/modules/proposals"
)

// openLeadsOf are the open leads linked to a client, such as one given a client record for a proposal.
func openLeadsOf(ctx context.Context, clientID int64) ([]Lead, error) {
	return model.Query[Lead]().WhereEq("client_id", clientID).WhereIn("stage", openStageValues()).Get(ctx)
}

// moveOnProposalSent moves a client's open lead to Proposal sent.
func moveOnProposalSent(ctx context.Context, e proposals.ProposalSent) error {
	found, err := openLeadsOf(ctx, e.Proposal.ClientID)
	if err != nil {
		return err
	}
	for _, lead := range found {
		if lead.Stage == ProposalSent {
			continue
		}
		note := fmt.Sprintf("Proposal %s sent: %s.", e.Proposal.Number, e.Proposal.Title)
		if err := Move(ctx, &lead, ProposalSent, note, nil); err != nil {
			return err
		}
	}

	return nil
}

// winOnProposalAccepted wins a client's open lead when it accepts a proposal.
func winOnProposalAccepted(ctx context.Context, e proposals.ProposalAccepted) error {
	found, err := openLeadsOf(ctx, e.Proposal.ClientID)
	if err != nil {
		return err
	}
	for _, lead := range found {
		if _, err := Convert(ctx, &lead, nil, nil); err != nil {
			return err
		}
	}

	return nil
}
