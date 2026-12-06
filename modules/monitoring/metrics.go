package monitoring

import (
	"cmp"
	"crypto/subtle"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/runs"
	"tradehall/updates"
)

// schedulerLate is how long the scheduler may go without starting a task before health fails.
// monitoring:check runs every five minutes.
const schedulerLate = 11 * time.Minute

// authorized checks the metrics token, sent as a bearer token or a token query parameter. With no
// token set, the endpoints don't exist.
func authorized(r *web.Request) *web.Response {
	token := module(r).token
	if token == "" {
		return web.Abort(http.StatusNotFound)
	}
	given := cmp.Or(r.BearerToken(), r.URL.Query().Get("token"))
	if subtle.ConstantTimeCompare([]byte(given), []byte(token)) != 1 {
		return web.Abort(http.StatusUnauthorized)
	}

	return nil
}

type check struct {
	Name string `json:"name"`
	// Status is ok, warning, or failing.
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// health answers 200 while Tradehall can do its work and 503 when it can't: the database is down,
// the scheduler stopped, or the queue backed up. Failed work is a warning, since retrying it is a
// person's call.
func health(r *web.Request) *web.Response {
	if denied := authorized(r); denied != nil {
		return denied
	}

	checks := []check{}
	if _, err := model.Query[Run]().Limit(1).Count(r); err != nil {
		checks = append(checks, check{"database", "failing", "The database didn't answer."})

		return web.JSON(map[string]any{"status": "failing", "checks": checks}).WithStatus(http.StatusServiceUnavailable)
	}
	checks = append(checks, check{"database", "ok", "Answering."})

	now := date.Now(r)
	options, err := current(r)
	if err != nil {
		return web.Fail(err)
	}
	queued, err := backlog(r)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case !queued.Supported:
		checks = append(checks, check{"queue", "ok", fmt.Sprintf("The %s queue driver can't count its jobs.", queued.Driver)})
	case queued.Oldest != nil && now.Sub(*queued.Oldest) >= time.Duration(options.BacklogMinutes)*time.Minute:
		checks = append(checks, check{"queue", "failing", fmt.Sprintf("%d jobs waiting, the oldest for %s.", queued.Pending, now.Sub(*queued.Oldest).Round(time.Second))})
	default:
		checks = append(checks, check{"queue", "ok", fmt.Sprintf("%d waiting, %d running.", queued.Pending, queued.Running)})
	}

	lastRan, err := schedulerLastRan(r)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case lastRan == nil:
		checks = append(checks, check{"scheduler", "warning", "No scheduled task has run yet."})
	case now.Sub(*lastRan) > schedulerLate:
		checks = append(checks, check{"scheduler", "failing", fmt.Sprintf("Last ran %s ago.", now.Sub(*lastRan).Round(time.Second))})
	default:
		checks = append(checks, check{"scheduler", "ok", fmt.Sprintf("Last ran %s ago.", now.Sub(*lastRan).Round(time.Second))})
	}

	_, failedCount, err := failedJobs(r, 0)
	if err != nil {
		return web.Fail(err)
	}
	if failedCount > 0 {
		checks = append(checks, check{"failed_jobs", "warning", plural(failedCount, "failed job") + " waiting."})
	} else {
		checks = append(checks, check{"failed_jobs", "ok", "None."})
	}

	status := "ok"
	for _, c := range checks {
		if c.Status == "failing" {
			status = "failing"
			break
		}
		if c.Status == "warning" {
			status = "warning"
		}
	}
	res := web.JSON(map[string]any{"status": status, "version": updates.Version, "checks": checks})
	if status == "failing" {
		return res.WithStatus(http.StatusServiceUnavailable)
	}

	return res
}

// metrics answers in the Prometheus text format.
func metrics(r *web.Request) *web.Response {
	if denied := authorized(r); denied != nil {
		return denied
	}

	var out strings.Builder
	gauge := func(name, help string) {
		fmt.Fprintf(&out, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
	}
	sample := func(name string, labels map[string]string, value float64) {
		out.WriteString(name)
		if len(labels) > 0 {
			keys := make([]string, 0, len(labels))
			for key := range labels {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			pairs := make([]string, len(keys))
			for i, key := range keys {
				pairs[i] = fmt.Sprintf("%s=%q", key, labels[key])
			}
			out.WriteString("{" + strings.Join(pairs, ",") + "}")
		}
		out.WriteString(" " + strconv.FormatFloat(value, 'f', -1, 64) + "\n")
	}

	gauge("tradehall_info", "Tradehall's version.")
	sample("tradehall_info", map[string]string{"version": updates.Version}, 1)

	now := date.Now(r)
	queued, err := backlog(r)
	if err != nil {
		return web.Fail(err)
	}
	if queued.Supported {
		gauge("tradehall_queue_jobs", "Jobs in the queue by state.")
		sample("tradehall_queue_jobs", map[string]string{"state": "pending"}, float64(queued.Pending))
		sample("tradehall_queue_jobs", map[string]string{"state": "delayed"}, float64(queued.Delayed))
		sample("tradehall_queue_jobs", map[string]string{"state": "running"}, float64(queued.Running))
		gauge("tradehall_queue_oldest_pending_seconds", "How long the oldest waiting job has waited.")
		oldest := 0.0
		if queued.Oldest != nil {
			oldest = now.Sub(*queued.Oldest).Seconds()
		}
		sample("tradehall_queue_oldest_pending_seconds", nil, oldest)
	}

	_, failedCount, err := failedJobs(r, 0)
	if err != nil {
		return web.Fail(err)
	}
	gauge("tradehall_failed_jobs", "Jobs that failed for good and wait to be retried or dismissed.")
	sample("tradehall_failed_jobs", nil, float64(failedCount))

	since := now.Add(-24 * time.Hour)
	gauge("tradehall_runs_24h", "Runs in the last 24 hours by source and status.")
	for _, kind := range []Kind{Job, Task} {
		rows, err := db.Table("monitoring_runs").Select("status").SelectRaw("count(*) as total").
			WhereEq("kind", kind).Where("created_at", ">=", since).GroupBy("status").
			Get[struct {
			Status string
			Total  int
		}](r)
		if err != nil {
			return web.Fail(err)
		}
		source := map[Kind]string{Job: jobsSource, Task: tasksSource}[kind]
		for _, row := range rows {
			sample("tradehall_runs_24h", map[string]string{"source": source, "status": row.Status}, float64(row.Total))
		}
	}
	for _, module := range core.RegistryFrom(r).Modules() {
		for _, source := range module.Runs() {
			counts, err := source.Counts(r, since)
			if err != nil {
				return web.Fail(err)
			}
			for _, status := range []runs.Status{runs.Queued, runs.Running, runs.Succeeded, runs.Failed, runs.Cancelled, runs.Skipped} {
				if count, ok := counts[status]; ok {
					sample("tradehall_runs_24h", map[string]string{"source": source.Key, "status": string(status)}, float64(count))
				}
			}
		}
	}

	lastRan, err := schedulerLastRan(r)
	if err != nil {
		return web.Fail(err)
	}
	if lastRan != nil {
		gauge("tradehall_scheduler_last_run_timestamp_seconds", "When the scheduler last started a task.")
		sample("tradehall_scheduler_last_run_timestamp_seconds", nil, float64(lastRan.Unix()))
	}

	tasks, err := scheduledTasks(r)
	if err != nil {
		return web.Fail(err)
	}
	gauge("tradehall_scheduled_task_last_success_timestamp_seconds", "When each scheduled task last succeeded.")
	for _, task := range tasks {
		if task.LastSuccess != nil {
			sample("tradehall_scheduled_task_last_success_timestamp_seconds", map[string]string{"task": task.Name}, float64(task.LastSuccess.Unix()))
		}
	}
	gauge("tradehall_scheduled_task_failing", "1 when a scheduled task's last run failed.")
	for _, task := range tasks {
		failing := 0.0
		if task.LastRun != nil && task.LastRun.Status == runs.Failed {
			failing = 1
		}
		sample("tradehall_scheduled_task_failing", map[string]string{"task": task.Name}, failing)
	}

	return web.Text(out.String()).WithHeader("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
}
