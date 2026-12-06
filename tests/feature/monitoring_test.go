package feature_test

import (
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	lmail "go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"tradehall/modules/agents"
	"tradehall/modules/automations"
	"tradehall/modules/monitoring"
	"tradehall/tests"
)

func monitoringRuns(t *testing.T, c *laraveltest.Client, kind monitoring.Kind) []monitoring.Run {
	t.Helper()

	found, err := model.Query[monitoring.Run]().WhereEq("kind", kind).OrderBy("id").Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func work(c *laraveltest.Client) {
	c.Command("queue:work --stop-when-empty").AssertSuccessful()
}

func TestOwnersSeeEveryMonitoringPage(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	tests.Page(c.ActingAs(owner).Get("/monitoring").AssertOK(), "Monitoring/Overview").AssertProp("can_manage", true)
	tests.Page(c.ActingAs(owner).Get("/monitoring/queue").AssertOK(), "Monitoring/Queue")
	tests.Page(c.ActingAs(owner).Get("/monitoring/schedule").AssertOK(), "Monitoring/Schedule")
	tests.Page(c.ActingAs(owner).Get("/monitoring/history?source=tasks&status=failed").AssertOK(), "Monitoring/History").
		AssertProp("filters.source", "tasks")
	tests.Page(c.ActingAs(owner).Get("/settings/monitoring").AssertOK(), "Monitoring/Settings").
		AssertProp("endpoints.enabled", false)
}

func TestMonitoringNeedsItsPermissions(t *testing.T) {
	c := tests.New(t)

	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/monitoring").AssertForbidden()

	viewer := tests.StaffWith(c, monitoring.ViewPermission)
	c.ActingAs(viewer).Get("/monitoring").AssertOK().AssertProp("can_manage", false)
	c.ActingAs(viewer).PostJSON("/monitoring/failed-jobs/retries", nil).AssertForbidden()
	c.ActingAs(viewer).Get("/settings/monitoring").AssertForbidden()
}

func TestTheScheduleListsEveryTask(t *testing.T) {
	c := tests.New(t)

	res := tests.Page(c.ActingAs(tests.Owner(c)).Get("/monitoring/schedule").AssertOK(), "Monitoring/Schedule")
	names := []string{}
	for _, task := range res.Prop[[]map[string]any]("tasks") {
		names = append(names, task["name"].(string))
	}
	if joined := strings.Join(names, ","); !strings.Contains(joined, "monitoring:check") || !strings.Contains(joined, "automations:prune") {
		t.Errorf("tasks: %s", joined)
	}
}

func TestAJobThatFailsForGoodIsLoggedAndCanBeRetried(t *testing.T) {
	c := tests.New(t, laraveltest.Queue("database"))
	owner := tests.Owner(c)

	if _, err := queue.Dispatch(c.Context(), agents.RunAgent{RunID: 424242}); err != nil {
		t.Fatal(err)
	}
	work(c)

	logged := monitoringRuns(t, c, monitoring.Job)
	if len(logged) != 1 || logged[0].Status != "failed" || logged[0].Name != "agents.run" || logged[0].Error == nil {
		t.Fatalf("job log: %+v", logged)
	}
	c.AssertDatabaseCount("failed_jobs", 1)

	failed, err := queue.From(c.Context()).Failed().All(c.Context())
	if err != nil || len(failed) != 1 {
		t.Fatalf("failed jobs: %v %v", failed, err)
	}
	c.ActingAs(owner).From("/monitoring/queue").PostJSON("/monitoring/failed-jobs/"+string(failed[0].ID)+"/retries", nil).
		AssertRedirect("/monitoring/queue")
	c.AssertDatabaseCount("failed_jobs", 0)
	c.AssertDatabaseCount("jobs", 1)
}

func TestAFailedJobCanBeDismissed(t *testing.T) {
	c := tests.New(t, laraveltest.Queue("database"))

	if _, err := queue.Dispatch(c.Context(), agents.RunAgent{RunID: 424242}); err != nil {
		t.Fatal(err)
	}
	work(c)
	failed, _ := queue.From(c.Context()).Failed().All(c.Context())

	c.ActingAs(tests.Owner(c)).From("/monitoring/queue").Delete("/monitoring/failed-jobs/" + string(failed[0].ID)).
		AssertRedirect("/monitoring/queue")
	c.AssertDatabaseCount("failed_jobs", 0)
}

func TestAWaitingJobCanBeCancelledUnlessAModuleOwnsIt(t *testing.T) {
	c := tests.New(t, laraveltest.Queue("database"))
	owner := tests.Owner(c)

	if err := lmail.To(owner.MailAddress()).Queue(c.Context(), monitoring.AlertMail{Problems: []monitoring.Problem{{Title: "Test"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Dispatch(c.Context(), automations.RunAutomation{RunID: 1}); err != nil {
		t.Fatal(err)
	}

	res := tests.Page(c.ActingAs(owner).Get("/monitoring/queue").AssertOK(), "Monitoring/Queue").
		AssertProp("backlog.pending", float64(2))
	var mailJob, automationJob float64
	for _, job := range res.Prop[[]map[string]any]("jobs") {
		if job["source"] == "automations" {
			automationJob = job["id"].(float64)
		} else {
			mailJob = job["id"].(float64)
		}
	}
	if mailJob == 0 || automationJob == 0 {
		t.Fatalf("jobs: %v", res.Prop[[]map[string]any]("jobs"))
	}

	c.ActingAs(owner).From("/monitoring/queue").Delete("/monitoring/queued-jobs/"+itoa(int64(automationJob))).
		AssertFlash("toast", "That job already started or finished, so there was nothing to cancel.")
	c.ActingAs(owner).From("/monitoring/queue").Delete("/monitoring/queued-jobs/"+itoa(int64(mailJob))).
		AssertFlash("toast", "Cancelled the job.")
	c.AssertDatabaseCount("jobs", 1)
}

func TestScheduledTaskRunsAreLogged(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	task := schedule.TaskInfo{Name: "invoicing:recur"}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(event.Dispatch(ctx, schedule.TaskStarting{Task: task}))
	must(event.Dispatch(ctx, schedule.TaskFinished{Result: schedule.Result{Task: task, Err: errors.New("Stripe is down"), Duration: 2 * time.Second}}))
	must(event.Dispatch(ctx, schedule.TaskStarting{Task: task}))
	must(event.Dispatch(ctx, schedule.TaskFinished{Result: schedule.Result{Task: task, Duration: time.Second}}))

	logged := monitoringRuns(t, c, monitoring.Task)
	if len(logged) != 2 || logged[0].Status != "failed" || *logged[0].Error != "Stripe is down" || logged[0].DurationMS != 2000 ||
		logged[1].Status != "succeeded" || logged[1].FinishedAt == nil {
		t.Fatalf("task log: %+v", logged)
	}
}

func TestAFailedAutomationRunCanBeRetriedWhenItDidNothing(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	automation := automationOn(t, c, "core.client_created", `export default function () { throw new Error("boom"); }`, nil)
	c.ActingAs(owner).PostJSON("/clients", map[string]any{"name": "Lakeshore Insurance"})

	first := runsOf(t, c, automation)[0]
	if first.Status != automations.Failed {
		t.Fatalf("run: %+v", first)
	}
	problems := c.ActingAs(owner).Get("/monitoring").AssertOK().Prop[[]map[string]any]("problems")
	if len(problems) != 1 || problems[0]["can_retry"] != true || problems[0]["source"] != "automations" {
		t.Fatalf("problems: %v", problems)
	}

	c.ActingAs(owner).From("/monitoring").PostJSON("/monitoring/runs/automations/"+itoa(first.ID)+"/retries", nil).
		AssertFlash("toast", "Queued a new run.")
	if runs := runsOf(t, c, automation); len(runs) != 2 || *runs[1].StartedBy != owner.ID {
		t.Fatalf("runs: %+v", runs)
	}
}

func TestQueuedRunsCanBeCancelled(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	automation := automationOn(t, c, "core.client_created", `export default function () {}`, nil)
	run := automations.Run{AutomationID: automation.ID, VersionID: *automation.VersionID, Logs: db.NewJSON([]string{}), Calls: db.NewJSON([]automations.Call{})}
	if err := model.Create(c.Context(), &run); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).From("/monitoring").PostJSON("/monitoring/runs/automations/"+itoa(run.ID)+"/cancellation", nil).
		AssertFlash("toast", "Cancelled the run.")
	c.AssertDatabaseHas("automation_runs", db.Values{"id": run.ID, "status": "cancelled"})
	c.ActingAs(owner).From("/monitoring").PostJSON("/monitoring/runs/automations/"+itoa(run.ID)+"/cancellation", nil).
		AssertFlash("toast", "That run already started, so it can't be cancelled.")

	agent := agents.Agent{Name: "Triage", Model: "claude-sonnet-5-5", Effort: "low", Instructions: "Triage.", Tools: db.NewJSON([]agents.AgentTool{}), Signals: db.NewJSON([]string{})}
	if err := agents.Create(c.Context(), &agent, *tests.StaffWith(c).RoleID); err != nil {
		t.Fatal(err)
	}
	agentRun := agents.AgentRun{AgentID: agent.ID, Trigger: agents.Manual, Input: "Hi", Transcript: db.NewJSON([]jsontext.Value{})}
	if err := model.Create(c.Context(), &agentRun); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(owner).From("/monitoring").PostJSON("/monitoring/runs/agents/"+itoa(agentRun.ID)+"/cancellation", nil).
		AssertFlash("toast", "Cancelled the run.")
	c.AssertDatabaseHas("agent_runs", db.Values{"id": agentRun.ID, "status": "cancelled"})
}

func TestCheckEmailsADigestOfFailures(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	owner := tests.Owner(c)
	ctx := c.Context()
	task := schedule.TaskInfo{Name: "updates:check"}
	if err := event.Dispatch(ctx, schedule.TaskFinished{Result: schedule.Result{Task: task, Err: errors.New("no route to host")}}); err != nil {
		t.Fatal(err)
	}

	problems, err := monitoring.Check(ctx)
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0].Title, "updates:check") {
		t.Fatalf("problems: %+v %v", problems, err)
	}
	mail.AssertQueued(func(m monitoring.AlertMail, queued lmail.QueuedEmail) bool {
		return queued.HasTo(owner.Email) && strings.Contains(m.Problems[0].Detail, "no route to host")
	})

	// The next check only reports what failed since.
	if problems, _ := monitoring.Check(ctx); len(problems) != 0 {
		t.Fatalf("reported twice: %+v", problems)
	}
	mail.AssertQueuedTimes[monitoring.AlertMail](1)
}

func TestCheckReportsABackedUpQueueOnce(t *testing.T) {
	c := tests.New(t, laraveltest.Queue("database"))
	mail := mailtest.New(c)
	tests.Owner(c)
	if _, err := queue.Dispatch(c.Context(), automations.RunAutomation{RunID: 1}); err != nil {
		t.Fatal(err)
	}

	if problems, _ := monitoring.Check(c.Context()); len(problems) != 0 {
		t.Fatalf("a fresh job counted as backed up: %+v", problems)
	}
	c.Travel(20 * time.Minute)
	problems, err := monitoring.Check(c.Context())
	if err != nil || len(problems) != 1 || problems[0].Title != "The queue is backed up" {
		t.Fatalf("problems: %+v %v", problems, err)
	}
	c.Travel(5 * time.Minute)
	if problems, _ := monitoring.Check(c.Context()); len(problems) != 0 {
		t.Fatalf("reported the backlog again: %+v", problems)
	}
	mail.AssertQueuedTimes[monitoring.AlertMail](1)
}

func TestAlertsCanBeTurnedOff(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	owner := tests.Owner(c)
	c.ActingAs(owner).From("/settings/monitoring").PutJSON("/settings/monitoring", map[string]any{
		"alerts": false, "backlog_minutes": 30, "keep_days": 7, "failed_keep_days": 14,
	}).AssertRedirect("/settings/monitoring")
	c.ActingAs(owner).Get("/settings/monitoring").AssertProp("settings.keep_days", float64(7))

	_ = event.Dispatch(c.Context(), schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "x"}, Err: errors.New("boom")}})
	if problems, _ := monitoring.Check(c.Context()); len(problems) != 1 {
		t.Fatalf("problems: %+v", problems)
	}
	mail.AssertNothingSent()
	mail.AssertQueuedTimes[monitoring.AlertMail](0)
}

func TestSettingsAreValidated(t *testing.T) {
	c := tests.New(t)

	c.ActingAs(tests.Owner(c)).PutJSON("/settings/monitoring", map[string]any{
		"alerts": true, "backlog_minutes": 0, "keep_days": 1000, "failed_keep_days": 14,
	}).AssertInvalid("backlog_minutes", "keep_days")
}

func TestPruneDeletesOldHistory(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	_ = event.Dispatch(ctx, schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "old"}}})
	c.Travel(31 * 24 * time.Hour)
	_ = event.Dispatch(c.Context(), schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "new"}}})

	c.Command("monitoring:prune").AssertSuccessful()

	logged := monitoringRuns(t, c, monitoring.Task)
	if len(logged) != 1 || logged[0].Name != "new" {
		t.Fatalf("log: %+v", logged)
	}
}

func TestHealthAndMetricsNeedTheirToken(t *testing.T) {
	c := tests.New(t)
	c.Get("/metrics").AssertNotFound()
	c.Get("/health").AssertNotFound()

	c = tests.New(t, laraveltest.Env(map[string]string{"TRADEHALL_METRICS_TOKEN": "s3cret-metrics-token"}))
	c.Get("/metrics").AssertUnauthorized()
	c.WithToken("wrong").Get("/health").AssertUnauthorized()

	_ = event.Dispatch(c.Context(), schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "monitoring:check"}}})
	c.WithToken("s3cret-metrics-token").Get("/health").AssertOK().
		AssertJSONPath("status", "ok").AssertJSONPath("checks.0.name", "database")
	c.Get("/metrics?token=s3cret-metrics-token").AssertOK().
		AssertSee("tradehall_failed_jobs 0").
		AssertSee(`tradehall_runs_24h{source="tasks",status="succeeded"} 1`).
		AssertSee(`tradehall_scheduled_task_last_success_timestamp_seconds{task="monitoring:check"}`)
}

func TestHealthFailsWhenTheSchedulerStops(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"TRADEHALL_METRICS_TOKEN": "s3cret-metrics-token"}))
	_ = event.Dispatch(c.Context(), schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "monitoring:check"}}})
	c.Travel(20 * time.Minute)

	c.WithToken("s3cret-metrics-token").Get("/health").AssertServiceUnavailable().AssertJSONPath("status", "failing")
}

func TestAgentsPruneOldFinishedRuns(t *testing.T) {
	c := tests.New(t)
	agent := agents.Agent{Name: "Triage", Model: "claude-sonnet-5-5", Effort: "low", Instructions: "Triage.", Tools: db.NewJSON([]agents.AgentTool{}), Signals: db.NewJSON([]string{})}
	if err := agents.Create(c.Context(), &agent, *tests.StaffWith(c).RoleID); err != nil {
		t.Fatal(err)
	}
	for _, status := range []agents.RunStatus{agents.Completed, agents.Queued} {
		run := agents.AgentRun{AgentID: agent.ID, Trigger: agents.Manual, Input: "Hi", Status: status, Transcript: db.NewJSON([]jsontext.Value{})}
		if err := model.Create(c.Context(), &run); err != nil {
			t.Fatal(err)
		}
	}

	c.Travel(181 * 24 * time.Hour)
	c.Command("agents:prune").AssertSuccessful()

	c.AssertDatabaseCount("agent_runs", 1)
	c.AssertDatabaseHas("agent_runs", db.Values{"status": "queued"})
}
