package assessments

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard lists checkups started and not yet finished.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleAssessments(ctx, user, viewAssessments)
	if err != nil {
		return nil, err
	}
	open, err := model.Query[Assessment]().Scope(visible).WhereEq("status", InProgress).OrderBy("performed_on").Limit(5).Get(ctx)
	if err != nil || len(open) == 0 {
		return nil, err
	}
	rows, err := summaries(ctx, open)
	if err != nil {
		return nil, err
	}
	items := make([]dashboard.Item, len(open))
	for i, assessment := range open {
		items[i] = dashboard.NewItem(assessment.Company, assessment.PerformedOn.Format("Jan 2"), assessmentPath(assessment)).
			WithBadge(fmt.Sprintf("%d of %d", rows[i]["answered"], rows[i]["total"]), dashboard.Neutral)
	}

	return []dashboard.Widget{dashboard.NewList("Checkups underway", "", items).WithHref("/checkups?status=in_progress")}, nil
}
