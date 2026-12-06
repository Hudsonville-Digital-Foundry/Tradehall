package monitoring

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/runs"
)

// ScheduledTask is a task in the schedule with its next and last run.
type ScheduledTask struct {
	Name       string     `json:"name"`
	Expression string     `json:"expression"`
	Schedule   string     `json:"schedule"`
	Next       *time.Time `json:"next"`
	// Locked is a task whose last run still holds its overlap lock, so it is running or stuck.
	Locked  bool      `json:"locked"`
	LastRun *runs.Run `json:"last_run"`
	// LastSuccess is when the task last finished without an error.
	LastSuccess *time.Time `json:"last_success"`
}

func scheduledTasks(ctx context.Context) ([]ScheduledTask, error) {
	s := module(ctx).schedule
	if s == nil {
		return []ScheduledTask{}, nil
	}
	listed, err := s.List(ctx, date.Now(ctx))
	if err != nil {
		return nil, err
	}

	tasks := make([]ScheduledTask, len(listed))
	for i, task := range listed {
		tasks[i] = ScheduledTask{
			Name:       task.Name,
			Expression: task.Expression,
			Schedule:   describeCron(task.Expression),
			Locked:     task.Locked,
		}
		if !task.Next.IsZero() {
			next := task.Next
			tasks[i].Next = &next
		}

		last, err := model.Query[Run]().WhereEq("kind", Task).WhereEq("name", task.Name).
			WhereNe("status", "skipped").OrderByDesc("created_at").OrderByDesc("id").First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
		if err == nil {
			run := logRun(last)
			tasks[i].LastRun = &run
		}

		success, err := model.Query[Run]().WhereEq("kind", Task).WhereEq("name", task.Name).
			WhereEq("status", "succeeded").OrderByDesc("created_at").OrderByDesc("id").First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return nil, err
		}
		if err == nil {
			tasks[i].LastSuccess = success.FinishedAt
		}
	}

	return tasks, nil
}

// schedulerLastRan is when the scheduler last started a task. monitoring:check runs every five
// minutes, so a scheduler that's running never goes longer than that without one.
func schedulerLastRan(ctx context.Context) (*time.Time, error) {
	last, err := model.Query[Run]().WhereEq("kind", Task).OrderByDesc("created_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	at := last.CreatedAt

	return &at, nil
}
