package support

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is what's waiting on staff, and the tickets to answer first.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleTickets(ctx, user, viewTickets)
	if err != nil {
		return nil, err
	}
	waiting, err := model.Query[Ticket]().Scope(visible).With("client").WhereEq("status", StatusOpen).OrderBy("updated_at").Get(ctx)
	if err != nil {
		return nil, err
	}

	mine, pressing := 0, 0
	for _, ticket := range waiting {
		if ticket.AssigneeID != nil && *ticket.AssigneeID == user.ID {
			mine++
		}
		if ticket.Priority == High || ticket.Priority == Urgent {
			pressing++
		}
	}

	var detail string
	switch {
	case pressing == 0 && mine == 0:
		detail = "None assigned to you"
	case pressing == 0:
		detail = fmt.Sprintf("%d assigned to you", mine)
	case mine == 0:
		detail = fmt.Sprintf("%d urgent or high priority", pressing)
	default:
		detail = fmt.Sprintf("%d urgent or high, %d yours", pressing, mine)
	}

	// Most urgent first, then whoever has waited longest.
	first := slices.Clone(waiting)
	slices.SortStableFunc(first, func(a, b Ticket) int { return cmp.Compare(b.Priority.rank(), a.Priority.rank()) })

	items := []dashboard.Item{}
	for _, ticket := range first[:min(len(first), 5)] {
		item := dashboard.NewItem(ticket.Subject, fmt.Sprintf("%s · #%d", ticket.Client.Name, ticket.ID), ticketPath(ticket))
		switch {
		case ticket.Priority == Urgent:
			item = item.WithBadge("Urgent", dashboard.Attention)
		case ticket.Priority == High:
			item = item.WithBadge("High", dashboard.Attention)
		case ticket.AssigneeID == nil:
			item = item.WithBadge("Unassigned", dashboard.Neutral)
		}
		items = append(items, item)
	}

	return []dashboard.Widget{
		dashboard.Count("Tickets waiting on staff", int64(len(waiting))).WithDetail(detail).WithHref("/tickets?status=open").AttentionIf(pressing > 0),
		dashboard.NewList("Tickets to answer", "No client is waiting on a reply.", items).WithHref("/tickets?status=open"),
	}, nil
}
