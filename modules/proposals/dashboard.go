package proposals

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is the value of proposals waiting on clients, and those to follow up first.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleProposals(ctx, user, viewProposals)
	if err != nil {
		return nil, err
	}
	waiting, err := model.Query[Proposal]().Scope(visible).With("client").WhereEq("status", Sent).OrderBy("expires_on").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(waiting) == 0 {
		return nil, nil
	}

	today := date.Today(ctx)
	total := numeric.FromInt(0)
	open, soon := 0, 0
	items := []dashboard.Item{}
	for _, proposal := range waiting {
		if proposal.IsExpired(today) {
			continue
		}
		open++
		total = total.Add(proposal.Total)
		left := today.DaysUntil(proposal.ExpiresOn)
		if left <= 7 {
			soon++
		}
		if len(items) < 5 {
			item := dashboard.NewItem(proposal.Title, fmt.Sprintf("%s · %s", proposal.Client.Name, proposal.Number), proposalPath(proposal))
			switch {
			case left <= 7:
				item = item.WithBadge(fmt.Sprintf("Expires in %d days", left), dashboard.Attention)
			case proposal.ViewedAt == nil:
				item = item.WithBadge("Not opened", dashboard.Neutral)
			}
			items = append(items, item)
		}
	}

	if open == 0 {
		return nil, nil
	}

	return []dashboard.Widget{
		dashboard.MoneyStat("Proposals out", total).
			WithDetail(fmt.Sprintf("%d waiting, %d expire this week", open, soon)).
			WithHref("/proposals").
			AttentionIf(soon > 0),
		dashboard.NewList("Proposals to follow up", "No proposal is waiting on a client.", items).WithHref("/proposals"),
	}, nil
}
