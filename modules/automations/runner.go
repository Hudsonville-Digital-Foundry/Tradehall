package automations

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/fields"
	"tradehall/core/models"
)

const (
	// maxDepth stops chains between automations: a person's change can start automations, and
	// their changes can start others, but changes from that second round start nothing.
	maxDepth = 2
	// maxAttempts is how often a run that failed before doing anything is tried.
	maxAttempts = 3
)

var retryDelays = []time.Duration{30 * time.Second, 5 * time.Minute}

// recordEvent keeps every catalog event and starts the automations listening for it. It never
// fails the code that published the event: problems are logged.
func recordEvent(ctx context.Context, e catalog.Event) error {
	if err := startAutomations(ctx, e); err != nil {
		slog.ErrorContext(ctx, "Automations couldn't handle an event", "event", e.Key, "error", err)
	}

	return nil
}

func startAutomations(ctx context.Context, e catalog.Event) error {
	payload, err := payloadOf(ctx, e.Key, e.ClientID, e.Data, date.Now(ctx), true)
	if err != nil {
		return err
	}
	stored := Event{Key: e.Key, ClientID: e.ClientID, ActorID: e.ActorID, Depth: e.Depth, Payload: db.NewJSON(payload)}
	if err := model.Create(ctx, &stored); err != nil {
		return err
	}

	listening, err := model.Query[Automation]().WhereEq("status", Active).WhereEq("trigger", e.Key).
		WhereNotNull("version_id").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, automation := range listening {
		if e.ActorID != nil && *e.ActorID == automation.UserID {
			continue
		}
		if e.Depth >= maxDepth {
			slog.WarnContext(ctx, "Stopped a chain of automations", "automation", automation.ID, "event", e.Key)
			continue
		}
		if _, err := start(ctx, automation, &stored); err != nil {
			return err
		}
	}

	return nil
}

// start records a run of the automation's live version on the event and queues it, unless the
// automation hit its rate limit.
func start(ctx context.Context, automation Automation, e *Event) (Run, error) {
	run := Run{
		AutomationID: automation.ID,
		VersionID:    *automation.VersionID,
		EventID:      &e.ID,
		Logs:         db.NewJSON([]string{}),
		Calls:        db.NewJSON([]Call{}),
	}

	recent, err := model.Query[Run]().WhereEq("automation_id", automation.ID).WhereEq("dry_run", false).
		Where("created_at", ">=", date.Now(ctx).Add(-time.Minute)).Count(ctx)
	if err != nil {
		return run, err
	}
	if limit := options(ctx).perMinute; recent >= limit {
		skipped := fmt.Sprintf("Skipped: the automation already ran %d times in the last minute.", limit)
		run.Status, run.Error = Skipped, &skipped
		return run, model.Create(ctx, &run)
	}

	if err := model.Create(ctx, &run); err != nil {
		return run, err
	}
	_, err = queue.Dispatch(ctx, RunAutomation{RunID: run.ID})

	return run, err
}

// payloadOf is the event a script receives: the published data, its key and time, and its client,
// with each record's custom fields. An example payload keeps the example's own fields.
func payloadOf(ctx context.Context, key string, clientID *int64, data map[string]any, at time.Time, live bool) (jsontext.Value, error) {
	payload := map[string]any{}
	for name, value := range data {
		payload[name] = value
	}
	payload["key"] = key
	payload["occurred_at"] = at.UTC().Format(time.RFC3339)

	if _, ok := payload["client"]; !ok {
		payload["client"] = nil
		if clientID != nil {
			client, err := model.Find[models.Client](ctx, *clientID)
			if err != nil && !db.IsNotFound(err) {
				return nil, err
			}
			if err == nil {
				// email and phone are the primary contact's, for scripts written when clients had their own.
				var email, phone *string
				primaries, err := models.PrimaryContacts(ctx, client.ID)
				if err != nil {
					return nil, err
				}
				if contact, ok := primaries[client.ID]; ok {
					email, phone = contact.Email, contact.Phone
				}
				payload["client"] = map[string]any{"id": client.ID, "name": client.Name, "email": email, "phone": phone}
			}
		}
	}
	if live {
		if err := fields.Attach(ctx, payload); err != nil {
			return nil, err
		}
	}

	return json.Marshal(payload)
}

// RunAutomation runs one queued run. It runs once per dispatch; Execute queues another attempt
// itself when a run failed before it changed anything.
type RunAutomation struct {
	RunID int64
}

func (RunAutomation) JobName() string { return "automations.run" }

func (RunAutomation) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 2 * time.Minute}
}

func (j RunAutomation) Handle(ctx context.Context) error {
	run, err := model.Find[Run](ctx, j.RunID)
	if err != nil {
		return err
	}

	return Execute(ctx, &run)
}

// Execute runs a queued run's version on its event, as the automation's account.
func Execute(ctx context.Context, run *Run) error {
	if run.Status != Queued {
		return nil
	}

	automation, err := model.Find[Automation](ctx, run.AutomationID)
	if err != nil {
		return err
	}
	version, err := model.Find[Version](ctx, run.VersionID)
	if err != nil {
		return err
	}
	account, err := model.Find[models.User](ctx, automation.UserID)
	if err != nil {
		return err
	}

	var e Event
	if run.EventID != nil {
		e, err = model.Find[Event](ctx, *run.EventID)
	} else {
		e, err = exampleEvent(ctx, version.Trigger)
	}
	if err != nil {
		return err
	}

	started := date.Now(ctx)
	err = model.Update(ctx, run, db.Values{"status": Running, "attempts": run.Attempts + 1, "started_at": started})
	if err != nil {
		return err
	}

	h, failure := perform(ctx, &account, version.Code, version.AllowedDomains.V, e, run.DryRun)

	status := Succeeded
	var message *string
	if failure != nil {
		status = Failed
		text := failure.Error()
		message = &text
	}
	retry := failure != nil && !run.DryRun && !h.performed && run.Attempts < maxAttempts
	if retry {
		status = Queued
	}

	err = model.Update(ctx, run, db.Values{
		"status":      status,
		"logs":        db.NewJSON(h.logs),
		"calls":       db.NewJSON(h.calls),
		"error":       message,
		"duration_ms": int(date.Now(ctx).Sub(started).Milliseconds()),
		"finished_at": date.Now(ctx),
	})
	if err != nil || run.DryRun {
		return err
	}

	if retry {
		_, err := queue.Delay(retryDelays[min(run.Attempts-1, len(retryDelays)-1)]).Dispatch(ctx, RunAutomation{RunID: run.ID})
		return err
	}

	return afterRun(ctx, &automation, run)
}

// perform runs code on an event and returns what it did. A Tradehall error, such as the database
// failing, is reported like a script error so the run log shows it.
func perform(ctx context.Context, account *models.User, code string, allowed []string, e Event, dry bool) (*host, error) {
	origin := catalog.WithOrigin(ctx, catalog.Origin{ActorID: account.ID, Depth: e.Depth + 1})
	h := newHost(origin, account, allowed, e.ClientID, dry)

	payload := e.Payload.V
	if len(payload) == 0 {
		payload = jsontext.Value("{}")
	}
	if len(payload) > maxEventBytes {
		return h, fmt.Errorf("The event is larger than %d KB, so the script didn't run.", maxEventBytes>>10)
	}

	module := options(ctx)
	err := module.engine.Run(origin, code, payload, h, module.limits)

	return h, err
}

// afterRun keeps the failure count, and pauses the automation once it fails too often in a row.
func afterRun(ctx context.Context, automation *Automation, run *Run) error {
	if run.Status != Failed {
		return model.Update(ctx, automation, db.Values{"consecutive_failures": 0, "last_run_at": date.Now(ctx)})
	}

	failures := automation.ConsecutiveFailures + 1
	values := db.Values{"consecutive_failures": failures, "last_run_at": date.Now(ctx)}
	pauseAfter := options(ctx).pauseAfter
	pausing := failures >= pauseAfter && automation.IsActive()
	if pausing {
		reason := fmt.Sprintf("Paused after %d failed runs in a row. The last error: %s", failures, *run.Error)
		values["status"], values["paused_reason"] = Paused, reason
	}
	if err := model.Update(ctx, automation, values); err != nil {
		return err
	}
	if !pausing {
		return nil
	}

	recipients, err := managers(ctx)
	if err != nil || len(recipients) == 0 {
		return err
	}

	return lmail.To(recipients...).Queue(ctx, PausedMail{
		Name:   automation.Name,
		Reason: *automation.PausedReason,
		URL:    urls.To(ctx, fmt.Sprintf("/automations/%d", automation.ID)),
	})
}

// PausedMail tells the people who manage automations that Tradehall paused one.
type PausedMail struct {
	Name   string
	Reason string
	URL    string
}

func (m PausedMail) Build() lmail.Message {
	return lmail.Message{
		Subject: fmt.Sprintf("Automation paused: %s", m.Name),
		View:    "automations::mail.paused",
		Data:    m,
	}
}

// Sample events

// samples are the events a dry run replays: the trigger's most recent real events, or its catalog
// example when it has none yet.
func samples(ctx context.Context, trigger string, most int) ([]Event, []string, error) {
	recent, err := model.Query[Event]().With("client").WhereEq("key", trigger).OrderByDesc("id").Limit(most).Get(ctx)
	if err != nil {
		return nil, nil, err
	}

	kind, ok := core.RegistryFrom(ctx).Event(trigger)
	if !ok {
		return nil, nil, fmt.Errorf("no event in the catalog is called %s", trigger)
	}

	if len(recent) == 0 {
		payload, err := payloadOf(ctx, trigger, nil, kind.Example, date.Now(ctx), false)
		if err != nil {
			return nil, nil, err
		}
		return []Event{{Key: trigger, Payload: db.NewJSON(payload)}}, []string{kind.Label + ", from the catalog's example"}, nil
	}

	labels := []string{}
	for _, e := range recent {
		label := kind.Label
		if e.Client != nil {
			label += ", " + e.Client.Name
		}
		labels = append(labels, label+", "+e.CreatedAt.Format("Jan 2 3:04 PM"))
	}

	return recent, labels, nil
}

// dryRun replays code against sample events with mail, HTTP, and changes recorded instead of done.
// Tools that only read run for real, as account.
func dryRun(ctx context.Context, account *models.User, code string, allowed []string, events []Event, labels []string) (DryRun, error) {
	result := DryRun{Samples: []Sample{}, Domains: []string{}, Secrets: []string{}, MissingSecrets: []string{}}

	for i, e := range events {
		h, err := perform(ctx, account, code, allowed, e, true)
		sample := Sample{Label: labels[i], Calls: h.calls, Logs: h.logs}
		if e.ID != 0 {
			sample.EventID = &e.ID
		}
		if err != nil {
			if _, ok := errors.AsType[*ScriptError](err); !ok && ctx.Err() != nil {
				return result, err
			}
			sample.Error = err.Error()
			result.Failures++
		}
		result.Samples = append(result.Samples, sample)

		for _, call := range h.calls {
			if call.Domain != "" && !slices.Contains(result.Domains, call.Domain) {
				result.Domains = append(result.Domains, call.Domain)
			}
			for _, name := range strings.Split(call.Secret, ", ") {
				if name != "" && !slices.Contains(result.Secrets, name) {
					result.Secrets = append(result.Secrets, name)
				}
			}
		}
	}

	for _, name := range result.Secrets {
		exists, err := model.Query[Secret]().WhereEq("name", name).Exists(ctx)
		if err != nil {
			return result, err
		}
		if !exists {
			result.MissingSecrets = append(result.MissingSecrets, name)
		}
	}

	return result, nil
}
