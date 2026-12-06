package monitoring

import (
	"context"
	"time"

	"go.laravel.com/schema"
)

type Kind string

const (
	Job  Kind = "job"
	Task Kind = "task"
)

// Run is one job attempt or one scheduled task run, as the queue worker and scheduler reported it.
type Run struct {
	ID   int64  `json:"id"`
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	// JobID, Connection, Queue, and Attempt are set for jobs.
	JobID      *string `json:"job_id" db:"job_id"`
	Connection *string `json:"connection"`
	Queue      *string `json:"queue"`
	Attempt    int     `json:"attempt" db:",default"`
	// Status is the job's outcome (succeeded, retrying, failed, released, deleted, debounced,
	// missing models) or the task's (running, succeeded, failed, skipped).
	Status     string     `json:"status"`
	Error      *string    `json:"error"`
	DurationMS int        `json:"duration_ms" db:"duration_ms,default"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Run) TableName() string { return "monitoring_runs" }

func createRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "monitoring_runs", func(table *schema.Blueprint) {
		table.ID()
		table.String("kind").Length(8)
		table.String("name")
		table.String("job_id").Length(36).Nullable()
		table.String("connection").Nullable()
		table.String("queue").Nullable()
		table.Integer("attempt").Default(0)
		table.String("status").Length(32)
		table.Text("error").Nullable()
		table.Integer("duration_ms").Default(0)
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Unique("job_id", "attempt")
		table.Index("kind", "name", "id")
		table.Index("status", "created_at")
		table.Index("created_at")
	})
}
