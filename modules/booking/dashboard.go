package booking

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard lists the next bookings.
func loadDashboard(ctx context.Context, _ *models.User) ([]dashboard.Widget, error) {
	upcoming, err := model.Query[Appointment]().With("service").WhereEq("status", Booked).
		Where("starts_at", ">", date.Now(ctx)).OrderBy("starts_at").Limit(5).Get(ctx)
	if err != nil || len(upcoming) == 0 {
		return nil, err
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return nil, err
	}

	items := []dashboard.Item{}
	for _, a := range upcoming {
		who := a.Name
		if a.Company != nil && *a.Company != "" {
			who = *a.Company
		}
		href := "/appointments"
		if a.LeadID != nil {
			href = fmt.Sprintf("/leads/%d", *a.LeadID)
		}
		items = append(items, dashboard.NewItem(who, a.Service.Name+" · "+when(a.StartsAt, options.Location()), href))
	}

	return []dashboard.Widget{dashboard.NewList("Coming up", "Nothing booked.", items).WithHref("/appointments")}, nil
}
