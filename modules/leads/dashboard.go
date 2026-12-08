package leads

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard shows checkups booked this month, the number that measures sales, and the open
// leads to call next.
func loadDashboard(ctx context.Context, _ *models.User) ([]dashboard.Widget, error) {
	open, err := model.Query[Lead]().WhereIn("stage", openStageValues()).Get(ctx)
	if err != nil {
		return nil, err
	}
	booked, err := model.Query[Activity]().WhereEq("to_stage", CheckupBooked).
		Where("created_at", ">=", date.FirstOfMonth(date.Now(ctx))).Count(ctx)
	if err != nil {
		return nil, err
	}
	if len(open) == 0 && booked == 0 {
		return nil, nil
	}

	today := date.Today(ctx)
	due := []Lead{}
	fresh := []Lead{}
	for _, lead := range open {
		switch {
		case lead.FollowUpOn != nil && !lead.FollowUpOn.After(today):
			due = append(due, lead)
		case lead.Stage == NewLead && lead.FollowUpOn == nil:
			fresh = append(fresh, lead)
		}
	}
	sortByFollowUp(due)

	items := []dashboard.Item{}
	for _, lead := range append(due, fresh...) {
		if len(items) == 5 {
			break
		}
		item := dashboard.NewItem(lead.Company, lead.Stage.Label(), leadPath(lead))
		switch {
		case lead.FollowUpOn == nil:
			item = item.WithBadge("New", dashboard.Neutral)
		case lead.FollowUpOn.Before(today):
			item = item.WithBadge(fmt.Sprintf("%d days late", lead.FollowUpOn.DaysUntil(today)), dashboard.Attention)
		default:
			item = item.WithBadge("Today", dashboard.Attention)
		}
		items = append(items, item)
	}

	return []dashboard.Widget{
		dashboard.Count("Checkups booked this month", int64(booked)).
			WithDetail(fmt.Sprintf("%d open leads, %d to follow up", len(open), len(due))).
			WithHref("/leads").
			AttentionIf(len(due) > 0),
		dashboard.NewList("Leads to follow up", "No lead needs a call today.", items).WithHref("/leads"),
	}, nil
}

func sortByFollowUp(leads []Lead) {
	for i := 1; i < len(leads); i++ {
		for j := i; j > 0 && leads[j].FollowUpOn.Before(*leads[j-1].FollowUpOn); j-- {
			leads[j], leads[j-1] = leads[j-1], leads[j]
		}
	}
}
