package monitoring

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"tradehall/core"
	"tradehall/core/runs"
)

// QueuedJob is a job waiting in, or being run from, the database queue.
type QueuedJob struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Queue string `json:"queue"`
	// State is pending, delayed, or running.
	State       string     `json:"state"`
	Attempts    int        `json:"attempts"`
	QueuedAt    time.Time  `json:"queued_at"`
	AvailableAt time.Time  `json:"available_at"`
	ReservedAt  *time.Time `json:"reserved_at"`
	// Source is the run source that owns the job, such as automations, whose page cancels it.
	Source string `json:"source"`
}

// Backlog is how much work the queue holds.
type Backlog struct {
	// Supported is false when the queue driver can't list or count its jobs.
	Supported bool       `json:"supported"`
	Driver    string     `json:"driver"`
	Pending   int        `json:"pending"`
	Delayed   int        `json:"delayed"`
	Running   int        `json:"running"`
	Oldest    *time.Time `json:"oldest_pending"`
}

// databaseQueue is the default queue connection when it stores jobs in a database table, with a
// context that uses the connection's database.
func databaseQueue(ctx context.Context) (config.QueueConnection, context.Context, bool) {
	cfg := config.From(ctx).Queue
	conn, ok := cfg.Connections[cfg.Default]
	if !ok || conn.Driver != "database" {
		return conn, ctx, false
	}
	conn.Table = cmp.Or(conn.Table, "jobs")
	if conn.Connection != "" {
		ctx = db.Connection(ctx, conn.Connection)
	}

	return conn, ctx, true
}

type jobRow struct {
	ID          int64
	Queue       string
	Payload     string
	Attempts    int
	ReservedAt  *time.Time
	AvailableAt time.Time
	CreatedAt   time.Time
}

func (row jobRow) state(now time.Time) string {
	switch {
	case row.ReservedAt != nil && row.ReservedAt.After(now.Add(-queue.Lease)):
		return "running"
	case row.AvailableAt.After(now):
		return "delayed"
	default:
		return "pending"
	}
}

func jobName(payload string) string {
	var decoded struct {
		Job string `json:"job"`
	}
	_ = json.Unmarshal([]byte(payload), &decoded)

	return cmp.Or(decoded.Job, "an unreadable job")
}

// queuedJobs lists the jobs in the database queue, running ones first, then oldest first.
func queuedJobs(ctx context.Context, limit int) ([]QueuedJob, error) {
	conn, qctx, ok := databaseQueue(ctx)
	if !ok {
		return []QueuedJob{}, nil
	}
	rows, err := db.Table(conn.Table).Select("id", "queue", "payload", "attempts", "reserved_at", "available_at", "created_at").
		OrderBy("id").Limit(limit).Get[jobRow](qctx)
	if err != nil {
		return nil, err
	}

	owners := jobOwners(ctx)
	now := date.Now(ctx)
	jobs := make([]QueuedJob, len(rows))
	for i, row := range rows {
		name := jobName(row.Payload)
		jobs[i] = QueuedJob{
			ID: row.ID, Name: name, Queue: row.Queue, State: row.state(now), Attempts: row.Attempts,
			QueuedAt: row.CreatedAt, AvailableAt: row.AvailableAt, ReservedAt: row.ReservedAt, Source: owners[name],
		}
	}
	slices.SortStableFunc(jobs, func(a, b QueuedJob) int {
		return cmp.Compare(boolRank(a.State != "running"), boolRank(b.State != "running"))
	})

	return jobs, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

// jobOwners maps the job names run sources own to the source's key.
func jobOwners(ctx context.Context) map[string]string {
	owners := map[string]string{}
	for _, module := range core.RegistryFrom(ctx).Modules() {
		for _, source := range module.Runs() {
			for _, name := range source.JobNames {
				owners[name] = source.Key
			}
		}
	}

	return owners
}

func backlog(ctx context.Context) (Backlog, error) {
	cfg := config.From(ctx).Queue
	conn, qctx, ok := databaseQueue(ctx)
	if !ok {
		driver := cfg.Connections[cfg.Default].Driver
		sizes, counted, err := queue.From(ctx).Sizes(ctx, cfg.Default, cfg.Connections[cfg.Default].Queue)
		if err != nil || !counted {
			return Backlog{Driver: driver}, err
		}

		return Backlog{Supported: true, Driver: driver, Pending: int(sizes.Pending), Delayed: int(sizes.Delayed), Running: int(sizes.Reserved)}, nil
	}

	now := date.Now(ctx)
	rows, err := db.Table(conn.Table).Select("id", "reserved_at", "available_at", "created_at").Get[jobRow](qctx)
	if err != nil {
		return Backlog{}, err
	}
	b := Backlog{Supported: true, Driver: conn.Driver}
	for _, row := range rows {
		switch row.state(now) {
		case "running":
			b.Running++
		case "delayed":
			b.Delayed++
		default:
			b.Pending++
			// A job waits from when it became available, so a delayed job isn't late.
			waiting := row.AvailableAt
			if b.Oldest == nil || waiting.Before(*b.Oldest) {
				b.Oldest = &waiting
			}
		}
	}

	return b, nil
}

// cancelQueued deletes a job that no worker has picked up, and reports whether it did.
func cancelQueued(ctx context.Context, id int64) (bool, error) {
	conn, qctx, ok := databaseQueue(ctx)
	if !ok {
		return false, nil
	}
	row, err := db.Table(conn.Table).Select("id", "payload", "reserved_at", "available_at", "created_at").
		WhereEq("id", id).First[jobRow](qctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, owned := jobOwners(ctx)[jobName(row.Payload)]; owned {
		return false, nil
	}

	deleted, err := db.Table(conn.Table).WhereEq("id", id).WhereNull("reserved_at").Delete(qctx)

	return deleted > 0, err
}

// FailedJob is a job that failed for good and waits to be retried or dismissed.
type FailedJob struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Connection string    `json:"connection"`
	Queue      string    `json:"queue"`
	Error      string    `json:"error"`
	FailedAt   time.Time `json:"failed_at"`
}

func failedJobs(ctx context.Context, limit int) ([]FailedJob, int, error) {
	store := queue.From(ctx).Failed()
	if store == nil {
		return []FailedJob{}, 0, nil
	}
	all, err := store.All(ctx)
	if err != nil {
		return nil, 0, err
	}

	jobs := []FailedJob{}
	for _, job := range all[:min(limit, len(all))] {
		jobs = append(jobs, FailedJob{
			ID: string(job.ID), Name: job.Name(), Connection: job.Connection, Queue: job.Queue,
			Error: job.Error, FailedAt: job.FailedAt,
		})
	}

	return jobs, len(all), nil
}

// sourceByKey finds a run source among the ones the registry offers.
func sourceByKey(sources []runs.Source, key string) (runs.Source, bool) {
	i := slices.IndexFunc(sources, func(source runs.Source) bool { return source.Key == key })
	if i < 0 {
		return runs.Source{}, false
	}

	return sources[i], true
}
