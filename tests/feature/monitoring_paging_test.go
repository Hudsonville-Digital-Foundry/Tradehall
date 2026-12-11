package feature_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/event"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"tradehall/core/models"
	"tradehall/modules/automations"
	"tradehall/modules/monitoring"
	"tradehall/tests"
)

// fakePushover answers like Pushover, accepting only the token app-good with the user user-good,
// and a watchdog at hc.example.
func fakePushover(c *laraveltest.Client) *httpclienttest.Fake {
	answer := httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if req.Data()["token"] != "app-good" || req.Data()["user"] != "user-good" {
			return httpclienttest.JSON(map[string]any{"status": 0, "errors": []string{"user identifier is invalid"}}).
				WithStatus(http.StatusBadRequest)
		}
		return httpclienttest.JSON(map[string]any{"status": 1, "receipt": "r1"})
	})

	return httpclienttest.New(c).PreventStrayRequests().
		Respond("api.pushover.net/1/users/validate.json", answer).
		Respond("api.pushover.net/1/messages.json", answer).
		Respond("hc.example/*", httpclienttest.Text("OK"))
}

func connectPushover(t *testing.T, c *laraveltest.Client, owner *models.User) {
	t.Helper()
	connectIntegration(c, owner, "pushover", map[string]string{"app_token": "app-good", "user_key": "user-good"}).
		AssertRedirect("/settings/integrations")
}

func pages(api *httpclienttest.Fake) []*httpclienttest.Request {
	sent := []*httpclienttest.Request{}
	for _, req := range api.Sent() {
		if strings.HasSuffix(req.URL, "/messages.json") {
			sent = append(sent, req)
		}
	}
	return sent
}

func TestConnectingPushoverChecksTheKeys(t *testing.T) {
	c := tests.New(t)
	fakePushover(c)
	owner := tests.Owner(c)

	connectIntegration(c, owner, "pushover", map[string]string{"app_token": "app-good", "user_key": "user-bad"}).
		AssertInvalid("pushover.user_key")
	connectPushover(t, c, owner)
	tests.Page(c.ActingAs(owner).Get("/settings/monitoring").AssertOK(), "Monitoring/Settings").
		AssertProp("paging.connected", true)
}

func TestABackedUpQueuePagesAndChecksIn(t *testing.T) {
	c := tests.New(t, laraveltest.Queue("database"))
	mailtest.New(c)
	api := fakePushover(c)
	owner := tests.Owner(c)
	connectPushover(t, c, owner)
	c.ActingAs(owner).From("/settings/monitoring").PutJSON("/settings/monitoring", map[string]any{
		"alerts": true, "backlog_minutes": 15, "keep_days": 30, "failed_keep_days": 30,
		"check_in_url": "https://hc.example/ping/abc",
	}).AssertRedirect("/settings/monitoring")
	if _, err := queue.Dispatch(c.Context(), automations.RunAutomation{RunID: 1}); err != nil {
		t.Fatal(err)
	}

	if _, err := monitoring.Check(c.Context()); err != nil {
		t.Fatal(err)
	}
	if sent := pages(api); len(sent) != 0 {
		t.Fatalf("paged with nothing urgent: %d", len(sent))
	}
	api.AssertSent(func(req *httpclienttest.Request) bool { return strings.HasPrefix(req.URL, "https://hc.example/") })

	c.Travel(20 * time.Minute)
	if _, err := monitoring.Check(c.Context()); err != nil {
		t.Fatal(err)
	}
	sent := pages(api)
	if len(sent) != 1 {
		t.Fatalf("pages: %d", len(sent))
	}
	if page := sent[0].Data(); page["priority"] != "2" || !strings.Contains(page["title"].(string), "queue is backed up") {
		t.Errorf("page: %v", page)
	}
}

func TestOrdinaryFailuresOnlyEmail(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	api := fakePushover(c)
	owner := tests.Owner(c)
	connectPushover(t, c, owner)
	_ = event.Dispatch(c.Context(), schedule.TaskFinished{Result: schedule.Result{Task: schedule.TaskInfo{Name: "updates:check"}, Err: errors.New("boom")}})

	problems, err := monitoring.Check(c.Context())
	if err != nil || len(problems) != 1 || problems[0].Urgent {
		t.Fatalf("problems: %+v %v", problems, err)
	}
	if sent := pages(api); len(sent) != 0 {
		t.Fatalf("paged for an ordinary failure: %d", len(sent))
	}
	mail.AssertQueuedTimes[monitoring.AlertMail](1)
}

func TestAFailedPageSkipsTheCheckIn(t *testing.T) {
	c := tests.New(t, laraveltest.Queue("database"), laraveltest.Env(map[string]string{"PUSHOVER_APP_TOKEN": "app-good", "PUSHOVER_USER_KEY": "user-revoked"}))
	mailtest.New(c)
	api := fakePushover(c)
	owner := tests.Owner(c)
	c.ActingAs(owner).From("/settings/monitoring").PutJSON("/settings/monitoring", map[string]any{
		"alerts": true, "backlog_minutes": 15, "keep_days": 30, "failed_keep_days": 30,
		"check_in_url": "https://hc.example/ping/abc",
	}).AssertRedirect("/settings/monitoring")
	if _, err := queue.Dispatch(c.Context(), automations.RunAutomation{RunID: 1}); err != nil {
		t.Fatal(err)
	}
	c.Travel(20 * time.Minute)

	if _, err := monitoring.Check(c.Context()); err == nil || !strings.Contains(err.Error(), "Pushover refused") {
		t.Fatalf("err: %v", err)
	}
	api.AssertNotSent(func(req *httpclienttest.Request) bool { return strings.HasPrefix(req.URL, "https://hc.example/") })
}

func TestTheCheckInAddressIsValidated(t *testing.T) {
	c := tests.New(t)

	c.ActingAs(tests.Owner(c)).PutJSON("/settings/monitoring", map[string]any{
		"alerts": true, "backlog_minutes": 15, "keep_days": 30, "failed_keep_days": 30, "check_in_url": "not a url",
	}).AssertInvalid("check_in_url")
}

func TestMonitoringTools(t *testing.T) {
	c := tests.New(t)
	api := fakePushover(c)
	owner := tests.Owner(c)

	status := runTool(t, c, owner, "monitoring_status", map[string]any{})
	if !strings.Contains(status, `"paging_connected":false`) || !strings.Contains(status, `"watchdog_set":false`) {
		t.Errorf("status: %s", status)
	}
	if _, err := callTool(c, owner, "monitoring_test_page", map[string]any{}); err == nil || !strings.Contains(err.Error(), "Pushover isn't connected") {
		t.Errorf("test page without Pushover: %v", err)
	}

	connectPushover(t, c, owner)
	runTool(t, c, owner, "monitoring_test_page", map[string]any{})
	sent := pages(api)
	if len(sent) != 1 || sent[0].Data()["priority"] != "2" || sent[0].Data()["expire"] != "120" {
		t.Fatalf("test pages: %d", len(sent))
	}

	viewer := tests.StaffWith(c, monitoring.ViewPermission)
	runTool(t, c, viewer, "monitoring_status", map[string]any{})
	if _, err := callTool(c, viewer, "monitoring_test_page", map[string]any{}); err == nil {
		t.Error("a viewer sent a test page")
	}
}
