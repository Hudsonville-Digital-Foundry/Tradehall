package domains

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/runs"
	"tradehall/modules/cloudflare"
)

func runSources() []runs.Source {
	return []runs.Source{{
		Key:        "domains",
		Label:      "Domain syncs",
		Permission: ManagePermission,
		JobNames:   []string{SyncDomains{}.JobName()},
		List:       listRuns,
		Counts:     countRuns,
		Retry:      retryRun,
		Cancel:     cancelRun,
	}, {
		Key:        "namecheap",
		Label:      "Namecheap syncs",
		Permission: ManagePermission,
		JobNames:   []string{SyncNamecheap{}.JobName()},
		List:       listNamecheapRuns,
		Counts:     countNamecheapRuns,
		Retry:      retryNamecheapRun,
		Cancel:     cancelNamecheapRun,
	}}
}

func listRuns(ctx context.Context, filter runs.Filter) ([]runs.Run, error) {
	query := model.Query[Sync]().With("connection").OrderByDesc("id")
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

func monitored(run Sync) runs.Run {
	name := fmt.Sprintf("Connection #%d", run.ConnectionID)
	if run.Connection != nil {
		name = run.Connection.Name
	}
	detail := run.Trigger
	if run.Status == Succeeded {
		detail = fmt.Sprintf("%s · %d domains, %d new", run.Trigger, run.Found, run.Added)
		if len(run.Warnings.V) > 0 {
			detail += fmt.Sprintf(", %d warnings", len(run.Warnings.V))
		}
	}
	var duration *int
	if run.StartedAt != nil && run.FinishedAt != nil {
		ms := int(run.FinishedAt.Sub(*run.StartedAt).Milliseconds())
		duration = &ms
	}

	return runs.Run{
		Source:     "domains",
		ID:         run.ID,
		Name:       name,
		Detail:     detail,
		Status:     runs.Status(run.Status),
		Error:      run.Error,
		Attempts:   1,
		DurationMS: duration,
		QueuedAt:   run.CreatedAt,
		StartedAt:  run.StartedAt,
		FinishedAt: run.FinishedAt,
		Href:       "/settings/domains",
		// A sync only reads Cloudflare and saves what it read, so running it again is always safe.
		CanRetry:  run.Status == Failed,
		CanCancel: run.Status == Queued,
	}
}

func countRuns(ctx context.Context, since time.Time) (map[runs.Status]int, error) {
	rows, err := db.Table("domain_syncs").Select("status").SelectRaw("count(*) as total").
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
		counts[runs.Status(row.Status)] = row.Total
	}

	return counts, nil
}

// retryRun queues a new sync of the same connection.
func retryRun(ctx context.Context, id int64, by *models.User) error {
	run, err := model.Find[Sync](ctx, id)
	if err != nil {
		return err
	}
	if run.Status != Failed {
		return runs.ErrNotAllowed
	}
	connection, err := model.Find[cloudflare.Connection](ctx, run.ConnectionID)
	if err != nil {
		return err
	}
	_, err = QueueSync(ctx, connection, "retry", &by.ID)

	return err
}

func cancelRun(ctx context.Context, id int64, _ *models.User) error {
	updated, err := model.Query[Sync]().WhereEq("id", id).WhereEq("status", Queued).
		Update(ctx, db.Values{"status": Cancelled, "finished_at": time.Now()})
	if err != nil {
		return err
	}
	if updated == 0 {
		return runs.ErrNotAllowed
	}

	return nil
}

func listNamecheapRuns(ctx context.Context, filter runs.Filter) ([]runs.Run, error) {
	query := model.Query[NamecheapSync]().OrderByDesc("id")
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
		detail := run.Trigger
		if run.Status == Succeeded {
			detail = fmt.Sprintf("%s · %d domains, %d new, %d priced", run.Trigger, run.Found, run.Added, run.Priced)
			if len(run.Warnings.V) > 0 {
				detail += fmt.Sprintf(", %d warnings", len(run.Warnings.V))
			}
		}
		var duration *int
		if run.StartedAt != nil && run.FinishedAt != nil {
			ms := int(run.FinishedAt.Sub(*run.StartedAt).Milliseconds())
			duration = &ms
		}
		list[i] = runs.Run{
			Source: "namecheap", ID: run.ID, Name: "Namecheap", Detail: detail, Status: runs.Status(run.Status),
			Error: run.Error, Attempts: 1, DurationMS: duration, QueuedAt: run.CreatedAt, StartedAt: run.StartedAt,
			FinishedAt: run.FinishedAt, Href: "/settings/domains",
			// A sync only reads Namecheap and saves what it read, so running it again is always safe.
			CanRetry: run.Status == Failed, CanCancel: run.Status == Queued,
		}
	}

	return list, nil
}

func countNamecheapRuns(ctx context.Context, since time.Time) (map[runs.Status]int, error) {
	rows, err := db.Table("namecheap_syncs").Select("status").SelectRaw("count(*) as total").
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
		counts[runs.Status(row.Status)] = row.Total
	}

	return counts, nil
}

func retryNamecheapRun(ctx context.Context, id int64, by *models.User) error {
	run, err := model.Find[NamecheapSync](ctx, id)
	if err != nil {
		return err
	}
	if run.Status != Failed {
		return runs.ErrNotAllowed
	}
	_, err = QueueNamecheap(ctx, "retry", &by.ID)

	return err
}

func cancelNamecheapRun(ctx context.Context, id int64, _ *models.User) error {
	updated, err := model.Query[NamecheapSync]().WhereEq("id", id).WhereEq("status", Queued).
		Update(ctx, db.Values{"status": Cancelled, "finished_at": time.Now()})
	if err != nil {
		return err
	}
	if updated == 0 {
		return runs.ErrNotAllowed
	}

	return nil
}
