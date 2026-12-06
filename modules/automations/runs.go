package automations

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"tradehall/core/models"
	"tradehall/core/runs"
)

func runSources() []runs.Source {
	return []runs.Source{{
		Key:        "automations",
		Label:      "Automations",
		Permission: Permission,
		JobNames:   []string{RunAutomation{}.JobName()},
		List:       listRuns,
		Counts:     countRuns,
		Retry:      retryRun,
		Cancel:     cancelRun,
	}}
}

func listRuns(ctx context.Context, filter runs.Filter) ([]runs.Run, error) {
	query := model.Query[Run]().With("automation", "event").WhereEq("dry_run", false).OrderByDesc("id")
	if filter.Status != "" {
		query = query.WhereEq("status", filter.Status)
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

func monitored(run Run) runs.Run {
	name, detail := fmt.Sprintf("Automation #%d", run.AutomationID), ""
	if run.Automation != nil {
		name = run.Automation.Name
	}
	if run.Event != nil {
		detail = run.Event.Key
	}
	var duration *int
	if run.FinishedAt != nil {
		duration = &run.DurationMS
	}

	return runs.Run{
		Source:     "automations",
		ID:         run.ID,
		Name:       name,
		Detail:     detail,
		Status:     runs.Status(run.Status),
		Error:      run.Error,
		Attempts:   run.Attempts,
		DurationMS: duration,
		QueuedAt:   run.CreatedAt,
		StartedAt:  run.StartedAt,
		FinishedAt: run.FinishedAt,
		Href:       fmt.Sprintf("/automation-runs/%d", run.ID),
		CanRetry:   retryable(run),
		CanCancel:  run.Status == Queued,
	}
}

// retryable is a real run that failed without doing anything, so running it again can't send an
// email or call an API twice.
func retryable(run Run) bool {
	if run.Status != Failed || run.DryRun {
		return false
	}
	for _, call := range run.Calls.V {
		if call.Performed {
			return false
		}
	}

	return true
}

func countRuns(ctx context.Context, since time.Time) (map[runs.Status]int, error) {
	rows, err := db.Table("automation_runs").Select("status").SelectRaw("count(*) as total").
		WhereEq("dry_run", false).Where("created_at", ">=", since).GroupBy("status").
		Get[struct {
		Status string
		Total  int
	}](ctx)
	if err != nil {
		return nil, err
	}

	counts := map[runs.Status]int{}
	for _, row := range rows {
		counts[runs.Status(row.Status)] = row.Total
	}

	return counts, nil
}

// retryRun queues a new run of the same version on the same event.
func retryRun(ctx context.Context, id int64, by *models.User) error {
	failed, err := model.Find[Run](ctx, id)
	if err != nil {
		return err
	}
	if !retryable(failed) {
		return runs.ErrNotAllowed
	}

	run := Run{
		AutomationID: failed.AutomationID,
		VersionID:    failed.VersionID,
		EventID:      failed.EventID,
		StartedBy:    &by.ID,
		Logs:         db.NewJSON([]string{}),
		Calls:        db.NewJSON([]Call{}),
	}
	if err := model.Create(ctx, &run); err != nil {
		return err
	}
	_, err = queue.Dispatch(ctx, RunAutomation{RunID: run.ID})

	return err
}

// cancelRun stops a queued run. Execute skips a run that isn't queued, so the job that carries it
// does nothing when a worker picks it up.
func cancelRun(ctx context.Context, id int64, by *models.User) error {
	reason := fmt.Sprintf("Cancelled by %s.", by.Name)
	cancelled, err := model.Query[Run]().WhereEq("id", id).WhereEq("status", Queued).
		Update(ctx, db.Values{"status": Cancelled, "error": reason, "finished_at": date.Now(ctx)})
	if err != nil {
		return err
	}
	if cancelled == 0 {
		return runs.ErrNotAllowed
	}

	return nil
}
