package monitoring

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"

	"tradehall/core"
	"tradehall/core/dashboard"
	"tradehall/core/models"
)

// loadDashboard flags background work that needs a person: failed jobs, failures in the last day,
// and a backed-up queue. It shows nothing while all is well.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	_, failedCount, err := failedJobs(ctx, 0)
	if err != nil {
		return nil, err
	}
	sources, err := core.RegistryFrom(ctx).RunsFor(ctx, user)
	if err != nil {
		return nil, err
	}
	now := date.Now(ctx)
	failures, err := failuresSince(ctx, sources, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	queued, err := backlog(ctx)
	if err != nil {
		return nil, err
	}
	options, err := current(ctx)
	if err != nil {
		return nil, err
	}

	items := []dashboard.Item{}
	if failedCount > 0 {
		items = append(items, dashboard.NewItem(plural(failedCount, "failed job"), "Waiting to be retried or dismissed",
			"/monitoring/queue").WithBadge("Failed", dashboard.Attention))
	}
	if failures > 0 {
		items = append(items, dashboard.NewItem(plural(failures, "failure")+" in the last day",
			"Jobs, scheduled tasks, automations, and agents", "/monitoring").WithBadge("Check", dashboard.Attention))
	}
	if queued.Oldest != nil && now.Sub(*queued.Oldest) >= time.Duration(options.BacklogMinutes)*time.Minute {
		items = append(items, dashboard.NewItem("The queue is backed up",
			fmt.Sprintf("Oldest job waiting %s. Is the worker running?", now.Sub(*queued.Oldest).Round(time.Minute)),
			"/monitoring/queue").WithBadge("Stuck", dashboard.Attention))
	}
	if len(items) == 0 {
		return nil, nil
	}

	return []dashboard.Widget{dashboard.NewList("Background work", "", items).WithHref("/monitoring")}, nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}
