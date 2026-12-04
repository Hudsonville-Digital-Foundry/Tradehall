package agents

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard is actions waiting for a person to approve, and how runs are going.
func loadDashboard(ctx context.Context, _ *models.User) ([]dashboard.Widget, error) {
	pending, err := model.Query[AgentAction]().With("agent").WhereEq("status", Pending).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	since := date.Now(ctx).AddDate(0, 0, -7)
	total, err := model.Query[AgentRun]().Where("created_at", ">=", since).Count(ctx)
	if err != nil {
		return nil, err
	}
	failed, err := model.Query[AgentRun]().Where("created_at", ">=", since).WhereEq("status", RunFailed).Count(ctx)
	if err != nil {
		return nil, err
	}

	var detail string
	switch {
	case total == 0:
		detail = "No runs in the last 7 days"
	case failed == 0:
		detail = fmt.Sprintf("%d runs in the last 7 days", total)
	default:
		detail = fmt.Sprintf("%d of %d runs failed this week", failed, total)
	}

	widgets := []dashboard.Widget{
		dashboard.Count("Agent actions to approve", int64(len(pending))).
			WithDetail(detail).WithHref("/agents").AttentionIf(len(pending) > 0 || failed > 0),
	}
	if len(pending) == 0 {
		return widgets, nil
	}

	registry := core.RegistryFrom(ctx)
	items := []dashboard.Item{}
	for _, action := range pending[:min(len(pending), 5)] {
		title := action.Tool
		if tool, ok := registry.Tool(action.Tool); ok {
			title = tool.Title
		}
		items = append(items, dashboard.NewItem(title, action.Agent.Name, fmt.Sprintf("/agent-runs/%d", action.AgentRunID)).
			WithBadge("Needs approval", dashboard.Attention))
	}

	return append(widgets, dashboard.NewList("Waiting for your approval", "", items).WithHref("/agents")), nil
}
