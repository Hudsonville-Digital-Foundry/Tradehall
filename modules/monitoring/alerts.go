package monitoring

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/core/runs"
	"tradehall/core/settings"
)

const (
	checkedKey = "monitoring.checked_at"
	backlogKey = "monitoring.backlog_alerted_at"
	// backlogRepeat is how long a backed-up queue waits before it's reported again.
	backlogRepeat = 6 * time.Hour
	// runLookback reaches back past the last check for module runs, which are listed by when they
	// were queued but may have failed later.
	runLookback = time.Hour
)

// Problem is one thing an alert reports.
type Problem struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// Urgent problems also page a phone through Pushover: a failed backup and a backed-up queue,
	// which usually means no worker is running.
	Urgent bool `json:"urgent"`
}

// urgentSources are the run sources whose failures page a phone.
var urgentSources = map[string]bool{"backups": true}

// Check finds background work that failed since the last check, and a queue that has backed up,
// emails a digest to the people who manage monitoring, pages a phone through Pushover for urgent
// problems, and then checks in with the outside watchdog, if one is set. monitoring:check runs it
// every five minutes.
func Check(ctx context.Context) ([]Problem, error) {
	now := date.Now(ctx)
	since, ok, err := settings.Get[time.Time](ctx, checkedKey)
	if err != nil {
		return nil, err
	}
	if !ok {
		since = now.Add(-5 * time.Minute)
	}
	options, err := current(ctx)
	if err != nil {
		return nil, err
	}

	problems, err := failuresAfter(ctx, since)
	if err != nil {
		return nil, err
	}
	stuck, err := backedUp(ctx, now, options)
	if err != nil {
		return nil, err
	}
	problems = append(stuck, problems...)

	if err := settings.Put(ctx, checkedKey, now); err != nil {
		return nil, err
	}
	link := urls.To(ctx, "/monitoring")

	var mailed error
	if options.Alerts && len(problems) > 0 {
		recipients, err := managers(ctx)
		if err == nil && len(recipients) > 0 {
			err = lmail.To(recipients...).Queue(ctx, AlertMail{Problems: problems, URL: link})
		}
		mailed = err
	}
	// The page goes straight to Pushover, not through the queue, because a stopped queue worker
	// is one of the things it reports.
	paged := pageUrgent(ctx, problems, link)
	if mailed != nil || paged != nil {
		// No check-in either, so the watchdog notices that alerts aren't getting out.
		return problems, errors.Join(mailed, paged)
	}

	return problems, checkIn(ctx, options.CheckInURL)
}

func failuresAfter(ctx context.Context, since time.Time) ([]Problem, error) {
	problems := []Problem{}

	if store := queue.From(ctx).Failed(); store != nil {
		failed, err := store.All(ctx)
		if err != nil {
			return nil, err
		}
		for _, job := range failed {
			if job.FailedAt.After(since) {
				problems = append(problems, Problem{
					Title:  "Job failed: " + shortJobName(job.Name()),
					Detail: firstLine(job.Error),
				})
			}
		}
	}

	tasks, err := model.Query[Run]().WhereEq("kind", Task).WhereEq("status", "failed").
		Where("finished_at", ">", since).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		problems = append(problems, Problem{Title: "Scheduled task failed: " + task.Name, Detail: firstLine(deref(task.Error))})
	}

	for _, module := range core.RegistryFrom(ctx).Modules() {
		for _, source := range module.Runs() {
			failed, err := source.List(ctx, runs.Filter{Status: runs.Failed, Since: since.Add(-runLookback), Limit: 50})
			if err != nil {
				return nil, err
			}
			for _, run := range failed {
				if run.FinishedAt != nil && run.FinishedAt.After(since) {
					problems = append(problems, Problem{
						Title:  fmt.Sprintf("%s run failed: %s", strings.TrimSuffix(source.Label, "s"), run.Name),
						Detail: firstLine(deref(run.Error)),
						Urgent: urgentSources[source.Key],
					})
				}
			}
		}
	}

	return problems, nil
}

// backedUp reports a job that has waited longer than the owner allows, which usually means no
// worker is running. It reports once every few hours while the queue stays backed up.
func backedUp(ctx context.Context, now time.Time, options Options) ([]Problem, error) {
	queued, err := backlog(ctx)
	if err != nil {
		return nil, err
	}
	limit := time.Duration(options.BacklogMinutes) * time.Minute
	if queued.Oldest == nil || now.Sub(*queued.Oldest) < limit {
		return nil, settings.Forget(ctx, backlogKey)
	}

	alerted, ok, err := settings.Get[time.Time](ctx, backlogKey)
	if err != nil || (ok && now.Sub(alerted) < backlogRepeat) {
		return nil, err
	}
	if err := settings.Put(ctx, backlogKey, now); err != nil {
		return nil, err
	}

	return []Problem{{
		Title: "The queue is backed up",
		Detail: fmt.Sprintf("%d jobs are waiting, the oldest for %s. Check that the queue worker is running.",
			queued.Pending, now.Sub(*queued.Oldest).Round(time.Minute)),
		Urgent: true,
	}}, nil
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len(line) > 300 {
		line = line[:300] + "…"
	}

	return line
}

// managers are the active people who may manage monitoring.
func managers(ctx context.Context) ([]lmail.Recipient, error) {
	staff, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	recipients := []lmail.Recipient{}
	for _, person := range staff {
		if person.IsServiceAccount() {
			continue
		}
		allowed, err := person.Can(ctx, ManagePermission)
		if err != nil {
			return nil, err
		}
		if allowed {
			recipients = append(recipients, person.MailAddress())
		}
	}

	return recipients, nil
}

// AlertMail is the digest of background work that failed.
type AlertMail struct {
	Problems []Problem
	URL      string
}

func (m AlertMail) Build() lmail.Message {
	subject := "Background work failed: " + m.Problems[0].Title
	if len(m.Problems) > 1 {
		subject = fmt.Sprintf("%d problems with background work", len(m.Problems))
	}

	return lmail.Message{Subject: subject, View: "monitoring::mail.alert", Data: m}
}

type checkCommand struct{}

func (*checkCommand) Name() string { return "monitoring:check" }
func (*checkCommand) Description() string {
	return "Email the people who manage monitoring about failed jobs, tasks, and runs"
}

func (*checkCommand) Run(ctx context.Context, out *console.Console) error {
	problems, err := Check(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Found %d problems.", len(problems)))

	return nil
}

type pruneCommand struct{}

func (*pruneCommand) Name() string { return "monitoring:prune" }
func (*pruneCommand) Description() string {
	return "Delete job and task history and failed jobs older than the monitoring settings keep"
}

func (*pruneCommand) Run(ctx context.Context, out *console.Console) error {
	history, failed, err := Prune(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Deleted %d history entries and %d failed jobs.", history, failed))

	return nil
}

// Prune deletes job and task history and failed jobs past the days the settings keep them.
func Prune(ctx context.Context) (int64, int64, error) {
	options, err := current(ctx)
	if err != nil {
		return 0, 0, err
	}
	now := date.Now(ctx)

	history, err := model.Query[Run]().Where("created_at", "<", now.AddDate(0, 0, -options.KeepDays)).Delete(ctx)
	if err != nil {
		return 0, 0, err
	}
	var failed int64
	if store := queue.From(ctx).Failed(); store != nil {
		failed, err = store.Flush(ctx, now.AddDate(0, 0, -options.FailedKeepDays))
	}

	return history, failed, err
}
