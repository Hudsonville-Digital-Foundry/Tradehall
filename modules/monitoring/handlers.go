package monitoring

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/runs"
	"tradehall/core/settings"
)

// sourceInfo names a source for the page's filters.
type sourceInfo struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// page is what every monitoring page shares: the sources the person may see and whether they may
// act.
func page(r *web.Request) ([]runs.Source, inertia.Props, error) {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return nil, nil, err
	}
	sources, err := core.RegistryFrom(r).RunsFor(r, user)
	if err != nil {
		return nil, nil, err
	}
	manage, err := user.Can(r, ManagePermission)
	if err != nil {
		return nil, nil, err
	}

	infos := []sourceInfo{{jobsSource, "Jobs"}, {tasksSource, "Scheduled tasks"}}
	for _, source := range sources {
		infos = append(infos, sourceInfo{source.Key, source.Label})
	}

	return sources, inertia.Props{"sources": infos, "can_manage": manage}, nil
}

func overview(r *web.Request) *web.Response {
	sources, props, err := page(r)
	if err != nil {
		return web.Fail(err)
	}

	queued, err := backlog(r)
	if err != nil {
		return web.Fail(err)
	}
	failed, failedCount, err := failedJobs(r, 10)
	if err != nil {
		return web.Fail(err)
	}
	day := date.Now(r).Add(-24 * time.Hour)
	failures, err := failuresSince(r, sources, day)
	if err != nil {
		return web.Fail(err)
	}
	problems, err := historyOf(r, sources, "", runs.Filter{Status: runs.Failed, Since: day, Limit: 20})
	if err != nil {
		return web.Fail(err)
	}
	// A job that failed for good is listed under failed jobs, with its retry button.
	problems = slices.DeleteFunc(problems, func(run runs.Run) bool { return run.Source == jobsSource })
	recent, err := historyOf(r, sources, "", runs.Filter{Limit: 15})
	if err != nil {
		return web.Fail(err)
	}
	lastRan, err := schedulerLastRan(r)
	if err != nil {
		return web.Fail(err)
	}
	options, err := current(r)
	if err != nil {
		return web.Fail(err)
	}

	props["backlog"] = queued
	props["backlog_minutes"] = options.BacklogMinutes
	props["failed_jobs"] = failed
	props["failed_count"] = failedCount
	props["failures_24h"] = failures
	props["problems"] = problems
	props["recent"] = recent
	props["scheduler_last_ran"] = lastRan

	livePage(props)

	return inertia.Render("Monitoring/Overview", props)
}

func queuePage(r *web.Request) *web.Response {
	_, props, err := page(r)
	if err != nil {
		return web.Fail(err)
	}

	queued, err := backlog(r)
	if err != nil {
		return web.Fail(err)
	}
	jobs, err := queuedJobs(r, 200)
	if err != nil {
		return web.Fail(err)
	}
	failed, failedCount, err := failedJobs(r, 100)
	if err != nil {
		return web.Fail(err)
	}

	props["backlog"] = queued
	props["jobs"] = jobs
	props["failed_jobs"] = failed
	props["failed_count"] = failedCount

	livePage(props)

	return inertia.Render("Monitoring/Queue", props)
}

func schedulePage(r *web.Request) *web.Response {
	_, props, err := page(r)
	if err != nil {
		return web.Fail(err)
	}

	tasks, err := scheduledTasks(r)
	if err != nil {
		return web.Fail(err)
	}
	lastRan, err := schedulerLastRan(r)
	if err != nil {
		return web.Fail(err)
	}

	props["tasks"] = tasks
	props["scheduler_last_ran"] = lastRan

	livePage(props)

	return inertia.Render("Monitoring/Schedule", props)
}

var filterStatuses = []runs.Status{runs.Queued, runs.Running, runs.Succeeded, runs.Failed, runs.Cancelled, runs.Skipped}

func history(r *web.Request) *web.Response {
	sources, props, err := page(r)
	if err != nil {
		return web.Fail(err)
	}

	query := r.URL.Query()
	key, status := query.Get("source"), runs.Status(query.Get("status"))
	if !slices.Contains(filterStatuses, status) {
		status = ""
	}
	if _, ok := sourceByKey(sources, key); !ok && key != jobsSource && key != tasksSource {
		key = ""
	}
	list, err := historyOf(r, sources, key, runs.Filter{Status: status, Limit: 100})
	if err != nil {
		return web.Fail(err)
	}

	props["runs"] = list
	props["filters"] = map[string]string{"source": key, "status": string(status)}
	props["statuses"] = filterStatuses

	livePage(props)

	return inertia.Render("Monitoring/History", props)
}

func authorizeManage(r *web.Request) (*models.User, error) {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return nil, err
	}

	return user, access.Authorize(r, user, ManagePermission)
}

func retryFailedJob(r *web.Request) *web.Response {
	if _, err := authorizeManage(r); err != nil {
		return web.Fail(err)
	}

	store := queue.From(r).Failed()
	if store == nil {
		return web.Abort(http.StatusNotFound)
	}
	job, found, err := store.Find(r, queue.JobID(r.PathValue("job")))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	if err := queue.From(r).Retry(r, job); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Queued %s to run again.", shortJobName(job.Name())))

	return web.Back()
}

func retryAllFailedJobs(r *web.Request) *web.Response {
	if _, err := authorizeManage(r); err != nil {
		return web.Fail(err)
	}

	store := queue.From(r).Failed()
	if store == nil {
		return web.Back()
	}
	all, err := store.All(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, job := range all {
		if err := queue.From(r).Retry(r, job); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Queued %d failed jobs to run again.", len(all)))

	return web.Back()
}

func forgetFailedJob(r *web.Request) *web.Response {
	if _, err := authorizeManage(r); err != nil {
		return web.Fail(err)
	}

	store := queue.From(r).Failed()
	if store == nil {
		return web.Abort(http.StatusNotFound)
	}
	forgot, err := store.Forget(r, queue.JobID(r.PathValue("job")))
	if err != nil {
		return web.Fail(err)
	}
	if !forgot {
		return web.Abort(http.StatusNotFound)
	}
	inertia.Flash(r, "toast", "Dismissed the failed job.")

	return web.Back()
}

func cancelQueuedJob(r *web.Request) *web.Response {
	if _, err := authorizeManage(r); err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("job")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	cancelled, err := cancelQueued(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if cancelled {
		inertia.Flash(r, "toast", "Cancelled the job.")
	} else {
		inertia.Flash(r, "toast", "That job already started or finished, so there was nothing to cancel.")
	}

	return web.Back()
}

// runSource finds the route's run source and run ID, among the sources the person may see.
func runSource(r *web.Request) (runs.Source, int64, *models.User, *web.Response) {
	user, err := authorizeManage(r)
	if err != nil {
		return runs.Source{}, 0, nil, web.Fail(err)
	}
	sources, err := core.RegistryFrom(r).RunsFor(r, user)
	if err != nil {
		return runs.Source{}, 0, nil, web.Fail(err)
	}
	source, ok := sourceByKey(sources, r.PathValue("source"))
	id, err := strconv.ParseInt(r.PathValue("run"), 10, 64)
	if !ok || err != nil {
		return runs.Source{}, 0, nil, web.Abort(http.StatusNotFound)
	}

	return source, id, user, nil
}

func retryRun(r *web.Request) *web.Response {
	source, id, user, failed := runSource(r)
	if failed != nil {
		return failed
	}

	err := source.Retry(r, id, user)
	switch {
	case errors.Is(err, runs.ErrNotAllowed):
		inertia.Flash(r, "toast", "That run already did something, so it wasn't run again. Open it to see what happened.")
	case err != nil:
		return web.Fail(err)
	default:
		inertia.Flash(r, "toast", "Queued a new run.")
	}

	return web.Back()
}

func cancelRun(r *web.Request) *web.Response {
	source, id, user, failed := runSource(r)
	if failed != nil {
		return failed
	}

	err := source.Cancel(r, id, user)
	switch {
	case errors.Is(err, runs.ErrNotAllowed):
		inertia.Flash(r, "toast", "That run already started, so it can't be cancelled.")
	case err != nil:
		return web.Fail(err)
	default:
		inertia.Flash(r, "toast", "Cancelled the run.")
	}

	return web.Back()
}

func editSettings(r *web.Request) *web.Response {
	if _, err := authorizeManage(r); err != nil {
		return web.Fail(err)
	}

	options, err := current(r)
	if err != nil {
		return web.Fail(err)
	}
	checkedIn, _, err := settings.Get[time.Time](r, checkedInKey)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Monitoring/Settings", inertia.Props{
		"settings": options,
		"paging": map[string]any{
			"connected":     currentPager(r).ready(),
			"checked_in_at": nonZero(checkedIn),
		},
		"endpoints": map[string]any{
			"enabled": module(r).token != "",
			"health":  urls.To(r, "/health"),
			"metrics": urls.To(r, "/metrics"),
		},
	})
}

type SettingsForm struct {
	Alerts         bool   `json:"alerts"`
	BacklogMinutes int    `json:"backlog_minutes"`
	KeepDays       int    `json:"keep_days"`
	FailedKeepDays int    `json:"failed_keep_days"`
	CheckInURL     string `json:"check_in_url"`
}

func (f *SettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.BacklogMinutes, rule.Required, rule.Between(1, 1440)),
		rule.Field(&f.KeepDays, rule.Required, rule.Between(1, 365)),
		rule.Field(&f.FailedKeepDays, rule.Required, rule.Between(1, 365)),
		rule.Field(&f.CheckInURL, rule.Max(500), rule.When(f.CheckInURL != "", rule.URL)),
	)
}

func updateSettings(r *web.Request) *web.Response {
	if _, err := authorizeManage(r); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[SettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	err = settings.Put(r, settingsKey, Options{
		Alerts: form.Alerts, BacklogMinutes: form.BacklogMinutes, KeepDays: form.KeepDays, FailedKeepDays: form.FailedKeepDays,
		CheckInURL: strings.TrimSpace(form.CheckInURL),
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Monitoring settings saved.")

	return web.Back()
}

func nonZero(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}

	return &at
}
