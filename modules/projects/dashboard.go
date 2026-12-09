package projects

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is the tasks coming due, and the signed-in person's own tasks.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	today := date.Of(date.Now(ctx))
	weekOut := today.AddDays(7)

	visible, err := visibleProjects(ctx, user, viewProjects)
	if err != nil {
		return nil, err
	}
	active, err := model.Query[Project]().Scope(visible).WhereEq("status", Active).Get(ctx)
	if err != nil {
		return nil, err
	}
	projects := map[int64]Project{}
	ids := []int64{}
	for _, project := range active {
		projects[project.ID] = project
		ids = append(ids, project.ID)
	}

	open, err := model.Query[Task]().Where("status", "!=", Done).WhereIn("project_id", ids).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	dueSoon, overdue := 0, 0
	mine := []Task{}
	for _, task := range open {
		if task.DueOn != nil && !task.DueOn.After(weekOut) {
			dueSoon++
		}
		if task.DueOn != nil && task.DueOn.Before(today) {
			overdue++
		}
		if task.AssigneeID != nil && *task.AssigneeID == user.ID {
			mine = append(mine, task)
		}
	}

	// Dated tasks first, soonest first; undated ones after.
	slices.SortStableFunc(mine, func(a, b Task) int {
		switch {
		case a.DueOn == nil && b.DueOn == nil:
			return 0
		case a.DueOn == nil:
			return 1
		case b.DueOn == nil:
			return -1
		default:
			return a.DueOn.DaysUntil(*b.DueOn) * -1
		}
	})

	items := []dashboard.Item{}
	for _, task := range mine[:min(len(mine), 5)] {
		project := projects[task.ProjectID]
		item := dashboard.NewItem(task.Title, project.Name, projectPath(project))
		switch {
		case task.DueOn != nil && task.DueOn.Before(today):
			item = item.WithBadge("Overdue", dashboard.Attention)
		case task.DueOn != nil && *task.DueOn == today:
			item = item.WithBadge("Due today", dashboard.Attention)
		case task.DueOn != nil:
			item = item.WithBadge("Due "+task.DueOn.Format("Jan 2"), dashboard.Neutral)
		case task.Status == Doing:
			item = item.WithBadge("In progress", dashboard.Neutral)
		}
		items = append(items, item)
	}

	detail := fmt.Sprintf("%d overdue", overdue)
	if overdue == 0 {
		noun := "projects"
		if len(projects) == 1 {
			noun = "project"
		}
		detail = fmt.Sprintf("Across %d active %s", len(projects), noun)
	}

	return []dashboard.Widget{
		dashboard.Count("Tasks due this week", int64(dueSoon)).WithDetail(detail).WithHref("/projects").AttentionIf(overdue > 0),
		dashboard.NewList("Your tasks", "No open tasks are assigned to you.", items).WithHref("/projects"),
	}, nil
}
