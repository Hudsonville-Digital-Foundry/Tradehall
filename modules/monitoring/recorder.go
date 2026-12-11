package monitoring

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"
)

// The worker fires JobFailed and then JobProcessed for an attempt that fails for good, and nothing
// waits for listeners, so both upsert the attempt's row on (job_id, attempt).

func recordJob(ctx context.Context, e queue.JobProcessed) error {
	now := date.Now(ctx)
	started := now.Add(-e.Duration)

	return upsertJob(ctx, e.Job, db.Values{
		"status":      e.Outcome.String(),
		"duration_ms": int(e.Duration.Milliseconds()),
		"started_at":  started,
		"finished_at": now,
	})
}

func recordJobFailure(ctx context.Context, e queue.JobFailed) error {
	message := "The job failed."
	if e.Err != nil {
		message = e.Err.Error()
	}

	return upsertJob(ctx, e.Job, db.Values{
		"status":      queue.Failed.String(),
		"error":       message,
		"finished_at": date.Now(ctx),
	})
}

func upsertJob(ctx context.Context, job queue.JobInfo, values db.Values) error {
	now := date.Now(ctx)
	row := db.Values{
		"kind":       Job,
		"name":       job.Name,
		"job_id":     string(job.ID),
		"connection": job.Connection,
		"queue":      job.Queue,
		"attempt":    job.Attempt,
		"created_at": now,
		"updated_at": now,
	}
	update := []string{"updated_at"}
	for column, value := range values {
		row[column] = value
		update = append(update, column)
	}

	_, err := db.Table("monitoring_runs").Upsert(ctx, []db.Values{row}, []string{"job_id", "attempt"}, update)

	return workChanged(ctx, err)
}

func recordTaskStart(ctx context.Context, e schedule.TaskStarting) error {
	now := date.Now(ctx)

	return workChanged(ctx, model.Create(ctx, &Run{Kind: Task, Name: e.Task.Name, Status: "running", StartedAt: &now}))
}

// recordTaskFinish completes the task's latest running row, or adds one when the start wasn't
// recorded.
func recordTaskFinish(ctx context.Context, e schedule.TaskFinished) error {
	now := date.Now(ctx)
	status := "succeeded"
	var message *string
	if e.Result.Err != nil {
		status = "failed"
		text := e.Result.Err.Error()
		message = &text
	}
	values := db.Values{
		"status":      status,
		"error":       message,
		"duration_ms": int(e.Result.Duration.Milliseconds()),
		"finished_at": now,
	}

	running, err := model.Query[Run]().WhereEq("kind", Task).WhereEq("name", e.Result.Task.Name).
		WhereEq("status", "running").OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		started := now.Add(-e.Result.Duration)
		return workChanged(ctx, model.Create(ctx, &Run{
			Kind: Task, Name: e.Result.Task.Name, Status: status, Error: message,
			DurationMS: int(e.Result.Duration / time.Millisecond), StartedAt: &started, FinishedAt: &now,
		}))
	}
	if err != nil {
		return err
	}

	return workChanged(ctx, model.Update(ctx, &running, values))
}

func recordTaskSkip(ctx context.Context, e schedule.TaskSkipped) error {
	now := date.Now(ctx)

	return workChanged(ctx, model.Create(ctx, &Run{Kind: Task, Name: e.Task.Name, Status: "skipped", StartedAt: &now, FinishedAt: &now}))
}
