// Package runs is how a module shows its background runs, such as automation or agent runs, on
// the monitoring page beside queued jobs and scheduled tasks, and lets owners retry or cancel them
// where that is safe.
//
// A module offers a Source from Module.Runs. The module keeps its own tables: a source reads them
// and changes them through the module's own functions.
package runs

import (
	"context"
	"errors"
	"time"

	"tradehall/core/models"
)

type Status string

const (
	Queued    Status = "queued"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
	Skipped   Status = "skipped"
)

// Run is one run as the monitoring page lists it.
type Run struct {
	Source string `json:"source"`
	ID     int64  `json:"id"`
	// Name is what ran, such as the automation's or agent's name.
	Name string `json:"name"`
	// Detail says why it ran, such as the event or signal.
	Detail     string     `json:"detail"`
	Status     Status     `json:"status"`
	Error      *string    `json:"error"`
	Attempts   int        `json:"attempts"`
	DurationMS *int       `json:"duration_ms"`
	QueuedAt   time.Time  `json:"queued_at"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// Href is the module's own page for the run.
	Href      string `json:"href"`
	CanRetry  bool   `json:"can_retry"`
	CanCancel bool   `json:"can_cancel"`
}

type Filter struct {
	// Status keeps only runs with this status, when set.
	Status Status
	// Since keeps only runs queued at or after it, when set.
	Since time.Time
	Limit int
}

// Source is one module's runs.
type Source struct {
	// Key names the source in URLs, such as "automations".
	Key   string
	Label string
	// Permission is who may see and act on these runs, besides holding the monitoring permission.
	Permission string
	// JobNames are the queue jobs that carry these runs. The queue list sends people to the source
	// to cancel them, since deleting the job alone would leave the run queued forever.
	JobNames []string

	List   func(ctx context.Context, filter Filter) ([]Run, error)
	Counts func(ctx context.Context, since time.Time) (map[Status]int, error)
	// Retry runs a failed run again, as a new run, when the run says CanRetry.
	Retry func(ctx context.Context, id int64, by *models.User) error
	// Cancel stops a queued run, when the run says CanCancel.
	Cancel func(ctx context.Context, id int64, by *models.User) error
}

// ErrNotAllowed is what Retry and Cancel return for a run that has moved on, such as one that
// started running before the person pressed Cancel.
var ErrNotAllowed = errors.New("runs: the run can't do that in its current state")
