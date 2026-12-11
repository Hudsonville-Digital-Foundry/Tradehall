package agents

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/runs"
)

func runSources() []runs.Source {
	return []runs.Source{{
		Key:        "agents",
		Label:      "Agents",
		Permission: Permission,
		JobNames:   []string{RunAgent{}.JobName()},
		List:       listRuns,
		Counts:     countRuns,
		Retry:      retryRun,
		Cancel:     cancelRun,
	}}
}

var statuses = map[RunStatus]runs.Status{
	Queued: runs.Queued, Running: runs.Running, Waiting: runs.Running, Completed: runs.Succeeded, RunFailed: runs.Failed, Cancelled: runs.Cancelled,
}

func listRuns(ctx context.Context, filter runs.Filter) ([]runs.Run, error) {
	query := model.Query[AgentRun]().With("agent").OrderByDesc("id")
	if filter.Status != "" {
		matching := []RunStatus{}
		for status, monitored := range statuses {
			if monitored == filter.Status {
				matching = append(matching, status)
			}
		}
		query = query.WhereIn("status", matching)
		if filter.Status == runs.Skipped {
			return []runs.Run{}, nil
		}
	}
	if !filter.Since.IsZero() {
		query = query.Where("created_at", ">=", filter.Since)
	}
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	list := make([]runs.Run, len(found))
	for i, run := range found {
		list[i] = monitored(run)
	}

	return list, nil
}

func monitored(run AgentRun) runs.Run {
	name := fmt.Sprintf("Agent #%d", run.AgentID)
	if run.Agent != nil {
		name = run.Agent.Name
	}
	detail := string(run.Trigger)
	if run.SignalKey != nil {
		detail = *run.SignalKey
	}
	var duration *int
	if run.StartedAt != nil && run.FinishedAt != nil {
		ms := int(run.FinishedAt.Sub(*run.StartedAt).Milliseconds())
		duration = &ms
	}
	attempts := 0
	if run.StartedAt != nil {
		attempts = 1
	}

	return runs.Run{
		Source:     "agents",
		ID:         run.ID,
		Name:       name,
		Detail:     detail,
		Status:     statuses[run.Status],
		Error:      run.Error,
		Attempts:   attempts,
		DurationMS: duration,
		QueuedAt:   run.CreatedAt,
		StartedAt:  run.StartedAt,
		FinishedAt: run.FinishedAt,
		Href:       fmt.Sprintf("/agent-runs/%d", run.ID),
		CanRetry:   retryable(run),
		CanCancel:  run.Status == Queued,
	}
}

// retryable is a run that failed before the agent used any tool, so running it again can't repeat
// something it already did.
func retryable(run AgentRun) bool {
	if run.Status != RunFailed {
		return false
	}
	for _, message := range run.Transcript.V {
		if strings.Contains(string(message), `"tool_use"`) {
			return false
		}
	}

	return true
}

func countRuns(ctx context.Context, since time.Time) (map[runs.Status]int, error) {
	rows, err := db.Table("agent_runs").Select("status").SelectRaw("count(*) as total").
		Where("created_at", ">=", since).GroupBy("status").
		Get[struct {
		Status string
		Total  int
	}](ctx)
	if err != nil {
		return nil, err
	}

	counts := map[runs.Status]int{}
	for _, row := range rows {
		counts[statuses[RunStatus(row.Status)]] += row.Total
	}

	return counts, nil
}

// retryRun starts a new run of the agent with the same task.
func retryRun(ctx context.Context, id int64, by *models.User) error {
	failed, err := model.Find[AgentRun](ctx, id)
	if err != nil {
		return err
	}
	if !retryable(failed) {
		return runs.ErrNotAllowed
	}
	agent, err := model.Find[Agent](ctx, failed.AgentID)
	if err != nil {
		return err
	}

	_, err = startRun(ctx, agent, start{
		Trigger:   failed.Trigger,
		SignalKey: failed.SignalKey,
		ClientID:  failed.ClientID,
		StartedBy: &by.ID,
		Input:     failed.Input,
	})

	return err
}

// cancelRun stops a queued run. Execute skips a run that isn't queued.
func cancelRun(ctx context.Context, id int64, by *models.User) error {
	reason := fmt.Sprintf("Cancelled by %s.", by.Name)
	cancelled, err := model.Query[AgentRun]().WhereEq("id", id).WhereEq("status", Queued).
		Update(ctx, db.Values{"status": Cancelled, "error": reason, "finished_at": date.Now(ctx)})
	if err != nil {
		return err
	}
	if cancelled == 0 {
		return runs.ErrNotAllowed
	}

	return event.Dispatch(ctx, RunChanged{RunID: id})
}

// failRun records an error that stopped a run partway, so it doesn't show as running forever.
func failRun(ctx context.Context, id int64, failure error) error {
	message := failure.Error()
	failed, err := model.Query[AgentRun]().WhereEq("id", id).WhereIn("status", []RunStatus{Queued, Running}).
		Update(ctx, db.Values{"status": RunFailed, "error": message, "finished_at": date.Now(ctx)})
	if err != nil || failed == 0 {
		return err
	}

	return event.Dispatch(ctx, RunChanged{RunID: id})
}

// pruneCommand deletes finished runs older than AGENTS_KEEP_DAYS, with their decided actions.
// Runs with an action still waiting for a person stay.
type pruneCommand struct{}

func (*pruneCommand) Name() string { return "agents:prune" }
func (*pruneCommand) Description() string {
	return "Delete finished agent runs older than AGENTS_KEEP_DAYS"
}

func (*pruneCommand) Run(ctx context.Context, out *console.Console) error {
	before := date.Now(ctx).AddDate(0, 0, -servicesOf(ctx).keepDays)
	waiting := db.Table("agent_actions").Select("agent_run_id").WhereEq("status", Pending)
	deleted, err := model.Query[AgentRun]().WhereIn("status", []RunStatus{Completed, RunFailed, Cancelled}).
		Where("created_at", "<", before).WhereNotIn("id", waiting).Delete(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Deleted %d runs.", deleted))

	return nil
}
