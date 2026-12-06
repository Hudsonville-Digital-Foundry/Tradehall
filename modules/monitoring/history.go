package monitoring

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/model"

	"tradehall/core/runs"
)

// The job and task log shows on the page as two more run sources.
const (
	jobsSource  = "jobs"
	tasksSource = "tasks"
)

var logStatuses = map[runs.Status][]string{
	runs.Running:   {"running"},
	runs.Succeeded: {"succeeded"},
	runs.Failed:    {"failed", "retrying"},
	runs.Skipped:   {"skipped", "released", "deleted", "debounced", "missing models"},
}

func logRuns(ctx context.Context, kind Kind, filter runs.Filter) ([]runs.Run, error) {
	query := model.Query[Run]().WhereEq("kind", kind).OrderByDesc("id")
	if filter.Status != "" {
		statuses, ok := logStatuses[filter.Status]
		if !ok {
			return []runs.Run{}, nil
		}
		query = query.WhereIn("status", statuses)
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
		list[i] = logRun(run)
	}

	return list, nil
}

func logRun(run Run) runs.Run {
	source, detail := tasksSource, "Scheduled task"
	if run.Kind == Job {
		source, detail = jobsSource, "Queue "+deref(run.Queue)
	}
	status := runs.Status(run.Status)
	for monitored, statuses := range logStatuses {
		if slices.Contains(statuses, run.Status) {
			status = monitored
		}
	}
	if run.Status == "retrying" {
		detail += ", will retry"
	}
	var duration *int
	if run.FinishedAt != nil {
		duration = &run.DurationMS
	}

	return runs.Run{
		Source:     source,
		ID:         run.ID,
		Name:       shortJobName(run.Name),
		Detail:     detail,
		Status:     status,
		Error:      run.Error,
		Attempts:   run.Attempt,
		DurationMS: duration,
		QueuedAt:   cmp.Or(deref(run.StartedAt), run.CreatedAt),
		StartedAt:  run.StartedAt,
		FinishedAt: run.FinishedAt,
	}
}

// shortJobName drops the Go package path from a job's default name, so
// "tradehall/modules/invoicing.SendInvoice" reads "invoicing.SendInvoice".
func shortJobName(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}

	return name
}

func deref[T any](value *T) T {
	var zero T
	if value == nil {
		return zero
	}

	return *value
}

// historyOf lists recent runs from one source, or from every source the person may see, newest
// first.
func historyOf(ctx context.Context, sources []runs.Source, key string, filter runs.Filter) ([]runs.Run, error) {
	all := []runs.Run{}
	add := func(list []runs.Run, err error) error {
		all = append(all, list...)
		return err
	}

	if key == "" || key == jobsSource {
		jobs, err := logRuns(ctx, Job, filter)
		if err != nil {
			return nil, err
		}
		// Mixed with every source, a module's own runs stand in for the jobs that carry them.
		if key == "" {
			owners := jobOwners(ctx)
			jobs = slices.DeleteFunc(jobs, func(run runs.Run) bool { return owners[run.Name] != "" })
		}
		all = append(all, jobs...)
	}
	if key == "" || key == tasksSource {
		if err := add(logRuns(ctx, Task, filter)); err != nil {
			return nil, err
		}
	}
	for _, source := range sources {
		if key == "" || key == source.Key {
			if err := add(source.List(ctx, filter)); err != nil {
				return nil, err
			}
		}
	}

	slices.SortStableFunc(all, func(a, b runs.Run) int { return b.QueuedAt.Compare(a.QueuedAt) })
	if filter.Limit > 0 && len(all) > filter.Limit {
		all = all[:filter.Limit]
	}

	return all, nil
}

// failuresSince counts failed job attempts, task runs, and module runs since a time.
func failuresSince(ctx context.Context, sources []runs.Source, since time.Time) (int, error) {
	total, err := model.Query[Run]().WhereEq("status", "failed").Where("created_at", ">=", since).Count(ctx)
	if err != nil {
		return 0, err
	}
	for _, source := range sources {
		counts, err := source.Counts(ctx, since)
		if err != nil {
			return 0, err
		}
		total += counts[runs.Failed]
	}

	return total, nil
}
