package monitoring

import (
	"context"
	"time"

	"go.laravel.com/date"

	"tradehall/core"
	"tradehall/core/settings"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "monitoring_status", Module: "monitoring", Title: "Check background work and alerting",
			Description: "How Tradehall's background work is doing: jobs waiting in the queue and how long the oldest has waited, " +
				"failures in the last 24 hours, when the scheduler last ran, and whether urgent alerts can reach a phone " +
				"(Pushover connected) and when the outside watchdog last got a check-in.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: ViewPermission, Effect: tools.Read, Run: statusTool,
		},
		{
			Name: "monitoring_test_page", Module: "monitoring", Title: "Send a test page",
			Description: "Page the phones on the connected Pushover account with an emergency alert, to check that urgent alerts " +
				"ring through silent mode and Do Not Disturb. It repeats every minute for two minutes unless acknowledged. " +
				"It wakes people up, so confirm with the user before sending it.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: ManagePermission, Effect: tools.Write, Run: testPageTool,
		},
	}
}

type statusResult struct {
	JobsWaiting      int        `json:"jobs_waiting"`
	OldestWaitingFor string     `json:"oldest_waiting_for,omitempty"`
	BacklogMinutes   int        `json:"backlog_limit_minutes"`
	Failures24h      int        `json:"failures_last_24h"`
	SchedulerLastRan *time.Time `json:"scheduler_last_ran"`
	PagingConnected  bool       `json:"paging_connected"`
	WatchdogSet      bool       `json:"watchdog_set"`
	LastCheckIn      *time.Time `json:"last_check_in"`
}

func statusTool(ctx context.Context, call tools.Invocation) (any, error) {
	sources, err := core.RegistryFrom(ctx).RunsFor(ctx, call.User)
	if err != nil {
		return nil, err
	}
	queued, err := backlog(ctx)
	if err != nil {
		return nil, err
	}
	now := date.Now(ctx)
	failures, err := failuresSince(ctx, sources, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	lastRan, err := schedulerLastRan(ctx)
	if err != nil {
		return nil, err
	}
	options, err := current(ctx)
	if err != nil {
		return nil, err
	}
	checkedIn, _, err := settings.Get[time.Time](ctx, checkedInKey)
	if err != nil {
		return nil, err
	}

	result := statusResult{
		JobsWaiting:      queued.Pending,
		BacklogMinutes:   options.BacklogMinutes,
		Failures24h:      failures,
		SchedulerLastRan: lastRan,
		PagingConnected:  currentPager(ctx).ready(),
		WatchdogSet:      options.CheckInURL != "",
		LastCheckIn:      nonZero(checkedIn),
	}
	if queued.Oldest != nil {
		result.OldestWaitingFor = now.Sub(*queued.Oldest).Round(time.Second).String()
	}

	return result, nil
}

func testPageTool(ctx context.Context, _ tools.Invocation) (any, error) {
	if err := sendTestPage(ctx); err != nil {
		return nil, err
	}

	return map[string]string{"sent": "A test page went to Pushover. It repeats every minute for two minutes unless acknowledged."}, nil
}
