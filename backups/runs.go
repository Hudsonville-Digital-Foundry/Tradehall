package backups

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/runs"
)

func (*Backups) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "backups",
		Name:        "Backups",
		Version:     "1.0.0",
		Description: "Scheduled database backups to the storage volume or a bucket.",
	}
}

// Runs puts backups on the monitoring page, beside queued jobs and scheduled tasks.
func (*Backups) Runs() []runs.Source {
	return []runs.Source{{
		Key:        "backups",
		Label:      "Backups",
		Permission: access.Storage,
		JobNames:   []string{RunBackup{}.JobName()},
		List:       listRuns,
		Counts:     countRuns,
		Retry:      retryRun,
		Cancel: func(context.Context, int64, *models.User) error {
			return runs.ErrNotAllowed
		},
	}}
}

var monitoredStatus = map[Status]runs.Status{Running: runs.Running, Succeeded: runs.Succeeded, Failed: runs.Failed}

var triggerLabels = map[Trigger]string{
	Scheduled:     "Scheduled",
	Manual:        "Back up now",
	Command:       "backup:run command",
	BeforeRestore: "Before a restore",
}

func listRuns(ctx context.Context, filter runs.Filter) ([]runs.Run, error) {
	query := model.Query[Run]().OrderByDesc("id")
	if filter.Status != "" {
		found := false
		for status, monitored := range monitoredStatus {
			if monitored == filter.Status {
				query, found = query.WhereEq("status", status), true
			}
		}
		if !found {
			return []runs.Run{}, nil
		}
	}
	if !filter.Since.IsZero() {
		query = query.Where("started_at", ">=", filter.Since)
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
		var duration *int
		if run.FinishedAt != nil {
			ms := int(run.FinishedAt.Sub(run.StartedAt).Milliseconds())
			duration = &ms
		}
		name := "Backup to " + where(run.Location)
		if run.Name != nil {
			name = *run.Name
		}
		started := run.StartedAt
		list[i] = runs.Run{
			Source:     "backups",
			ID:         run.ID,
			Name:       name,
			Detail:     triggerLabels[run.Trigger],
			Status:     monitoredStatus[run.Status],
			Error:      run.Error,
			Attempts:   1,
			DurationMS: duration,
			QueuedAt:   run.StartedAt,
			StartedAt:  &started,
			FinishedAt: run.FinishedAt,
			Href:       "/settings/backups",
			CanRetry:   run.Status == Failed && run.Trigger != BeforeRestore,
		}
	}

	return list, nil
}

func countRuns(ctx context.Context, since time.Time) (map[runs.Status]int, error) {
	rows, err := db.Table("backup_runs").Select("status").SelectRaw("count(*) as total").
		Where("started_at", ">=", since).GroupBy("status").
		Get[struct {
		Status string
		Total  int
	}](ctx)
	if err != nil {
		return nil, err
	}

	counts := map[runs.Status]int{}
	for _, row := range rows {
		counts[monitoredStatus[Status(row.Status)]] += row.Total
	}

	return counts, nil
}

// retryRun backs up again. A backup changes nothing but its own file, so retrying is always safe.
func retryRun(ctx context.Context, id int64, by *models.User) error {
	failed, err := model.Find[Run](ctx, id)
	if err != nil {
		return err
	}
	if failed.Status != Failed || failed.Trigger == BeforeRestore {
		return runs.ErrNotAllowed
	}

	_, err = Start(ctx, Manual, failed.Location, &by.ID)

	return err
}
