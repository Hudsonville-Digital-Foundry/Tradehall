package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	lmail "go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/agents"
	"tradehall/tests"
)

// haikuAnswer is a finished Claude Haiku 5.5 turn that used 2 million input and 1 million output
// tokens, which list at $0.20 and $0.50 for prompts under 100,000 tokens; each call counts on its
// own, so this one is over the threshold and prices at $0.50 + $1.00 + $2.50 = $4.00.
func haikuAnswer(text string, input, cacheRead, output int) httpclienttest.Response {
	return httpclienttest.JSON(map[string]any{
		"id": "msg_h", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
		"content":     []map[string]string{{"type": "text", "text": text}},
		"stop_reason": "end_turn",
		"usage":       map[string]int{"input_tokens": input, "cache_read_input_tokens": cacheRead, "output_tokens": output},
	})
}

func TestEveryClaudeCallIsPricedAndShownAsThisMonthsSpend(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c, []string{"support.tickets.view"}, nil, nil, nil)
	model.Query[agents.Agent]().WhereEq("id", agent.ID).Update(c.Context(), db.Values{"model": "claude-haiku-5-5"})
	httpclienttest.New(c).Respond(claudeAPI, haikuAnswer("Done.", 10_000, 50_000, 2_000))

	owner := tests.Owner(c)
	ask(t, c, agent, "Check the queue.", owner)

	// 10,000 × $0.10 + 50,000 × $0.01 + 2,000 × $0.50 per million = $0.0010 + $0.0005 + $0.0010.
	c.AssertDatabaseHas("agent_usage", db.Values{
		"agent_id": agent.ID, "model": "claude-haiku-5-5", "purpose": "manual",
		"input_tokens": 10_000, "cache_read_tokens": 50_000, "output_tokens": 2_000, "cost_micros": 2_500,
	})

	usage := runTool(t, c, owner, "agents_usage", map[string]any{})
	if !strings.Contains(usage, `"spent":"$0.003"`) || !strings.Contains(usage, `"name":"Support triage"`) {
		t.Errorf("agents_usage = %s", usage)
	}
}

func TestHaikuPromptsOver100kTokensCostMore(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c, []string{"support.tickets.view"}, nil, nil, nil)
	model.Query[agents.Agent]().WhereEq("id", agent.ID).Update(c.Context(), db.Values{"model": "claude-haiku-5-5"})
	httpclienttest.New(c).Respond(claudeAPI, haikuAnswer("Done.", 120_000, 0, 1_000))

	ask(t, c, agent, "Read everything.", tests.Owner(c))

	// 120,000 × $0.50 + 1,000 × $2.50 per million.
	c.AssertDatabaseHas("agent_usage", db.Values{"agent_id": agent.ID, "cost_micros": 62_500})
}

func TestASpentBudgetStopsAgentsAndEmailsOnce(t *testing.T) {
	c := tests.New(t, withClaude)
	mail := mailtest.New(c)
	agent := agentWith(t, c, []string{"support.tickets.view", "support.tickets.manage"}, nil, []string{"support.ticket_opened"}, nil)
	owner := tests.Owner(c)

	// $1 a month; Opus 5.5 at 200,000 input and 10,000 output tokens is $0.80 + $0.20.
	c.ActingAs(owner).PutJSON("/agents/budget", map[string]any{"dollars": 1}).AssertRedirect("/agents")
	claude := httpclienttest.New(c).Respond(claudeAPI, httpclienttest.JSON(map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content": []map[string]string{{"type": "text", "text": "Done."}}, "stop_reason": "end_turn",
		"usage": map[string]int{"input_tokens": 200_000, "output_tokens": 10_000},
	}))
	ask(t, c, agent, "Big job.", owner)
	claude.AssertSentCount(1)

	mail.AssertQueued(func(m agents.BudgetMail, _ lmail.QueuedEmail) bool { return m.Reached && m.Budget == "$1.00" })

	// A signal now starts nothing, and a run by hand fails without calling Claude.
	c.ActingAs(tests.ContactOf(c, tests.Client(c))).Post("/portal/tickets", url.Values{
		"subject": {"Can't print"}, "body": {"The printer shows an error."}, "priority": {"normal"},
	}).AssertRedirectContains("/portal/tickets/")
	if count, _ := model.Query[agents.AgentRun]().WhereEq("trigger", "signal").Count(c.Context()); count != 0 {
		t.Errorf("a signal started %d runs over budget", count)
	}
	ask(t, c, agent, "Another.", owner)
	claude.AssertSentCount(1)
	failed, err := model.Query[agents.AgentRun]().WhereEq("agent_id", agent.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != agents.RunFailed || failed.Error == nil || !strings.Contains(*failed.Error, "budget of $1.00 is used up") {
		t.Errorf("the run over budget is %q: %v", failed.Status, failed.Error)
	}
	mail.AssertQueuedTimes[agents.BudgetMail](1)

	// A new month starts fresh.
	c.Travel(32 * 24 * time.Hour)
	ask(t, c, agent, "Next month.", owner)
	claude.AssertSentCount(2)
}

func TestAnAgentsOwnBudgetStopsOnlyThatAgent(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c, []string{"support.tickets.view"}, nil, nil, nil)
	cents := int64(10)
	model.Query[agents.Agent]().WhereEq("id", agent.ID).Update(c.Context(), db.Values{"monthly_budget_cents": cents})
	claude := httpclienttest.New(c).Respond(claudeAPI, finished("Done."))
	owner := tests.Owner(c)

	// 1,200 input and 80 output tokens on Opus 5.5 is $0.0064 a run, so the 10 cents last 16 runs.
	for range 17 {
		ask(t, c, agent, "Go.", owner)
	}
	claude.AssertSentCount(16)

	if blocked, _, _ := settings.Get[agents.Budget](c.Context(), "agents.budget"); blocked.MonthlyCents != 0 {
		t.Errorf("the overall budget is %d cents, want none", blocked.MonthlyCents)
	}
}

func TestQuickQuestionsUseHaikuAndCountTowardTheBudget(t *testing.T) {
	c := withAttendant(t)
	claude := newFakeTwilio(c).api.Respond(claudeAPI, httpclienttest.JSON(map[string]any{
		"id": "msg_q", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
		"content": []map[string]string{{"type": "text", "text": `{"spam":true,"reason":"prize scam"}`}}, "stop_reason": "end_turn",
		"usage": map[string]int{"input_tokens": 400, "output_tokens": 30},
	}))

	postText(c, "+15175550199", "You won a free cruise! Claim at http://x.example")

	claude.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["model"] == "claude-haiku-5-5" })
	c.AssertDatabaseHas("agent_usage", db.Values{"purpose": "Text screening", "model": "claude-haiku-5-5", "agent_id": nil})
}

func TestADailyAgentRunsOnceADayAndEmailsItsSummary(t *testing.T) {
	c := tests.New(t, withClaude)
	mail := mailtest.New(c)
	tests.Owner(c)
	agent := agentWith(t, c, []string{"support.tickets.view"}, nil, nil, nil)
	at, task := "07:00", "Write the morning digest."
	model.Query[agents.Agent]().WhereEq("id", agent.ID).Update(c.Context(), db.Values{"daily_at": at, "daily_task": task})
	claude := httpclienttest.New(c).Respond(claudeAPI, finished("**Nothing needs you today.**"))

	morning := time.Date(2027, 3, 3, 6, 30, 0, 0, time.Local)
	c.TravelTo(morning)
	if started, err := agents.StartDue(c.Context()); err != nil || started != 0 {
		t.Fatalf("before 7:00 StartDue started %d (%v)", started, err)
	}
	c.TravelTo(morning.Add(40 * time.Minute))
	if started, err := agents.StartDue(c.Context()); err != nil || started != 1 {
		t.Fatalf("after 7:00 StartDue started %d (%v)", started, err)
	}
	if started, _ := agents.StartDue(c.Context()); started != 0 {
		t.Errorf("a second check the same day started %d", started)
	}
	claude.AssertSentCount(1)
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		system, _ := req.Data()["system"].(string)
		first, _ := sentMessages(req)[0].(map[string]any)
		return strings.Contains(system, "scheduled daily run") && first["content"] == task
	})
	mail.AssertQueued(func(m agents.DailyMail, _ lmail.QueuedEmail) bool {
		return m.Agent == "Support triage" && strings.Contains(string(m.Summary), "<strong>Nothing needs you today.</strong>")
	})

	c.TravelTo(morning.Add(24*time.Hour + 40*time.Minute))
	if started, err := agents.StartDue(c.Context()); err != nil || started != 1 {
		t.Errorf("the next morning StartDue started %d (%v)", started, err)
	}
}

func TestTheAgentFormSavesABudgetAndADailySchedule(t *testing.T) {
	c := tests.New(t)
	agent := agentWith(t, c, []string{"support.tickets.view"}, nil, nil, nil)
	owner := tests.Owner(c)
	account, _ := model.Find[models.User](c.Context(), agent.UserID)
	form := map[string]any{
		"name": "Ops desk", "role_id": *account.RoleID, "model": "claude-haiku-5-5", "effort": "low",
		"instructions": "Keep things running.", "active": true, "monthly_budget": 5, "daily_at": "7:00", "daily_task": "Digest.",
	}

	c.ActingAs(owner).PutJSON(fmt.Sprintf("/agents/%d", agent.ID), form).AssertInvalid("daily_at")

	form["daily_at"] = "07:00"
	c.ActingAs(owner).PutJSON(fmt.Sprintf("/agents/%d", agent.ID), form).AssertRedirect(fmt.Sprintf("/agents/%d", agent.ID))
	c.AssertDatabaseHas("agents", db.Values{"id": agent.ID, "monthly_budget_cents": 500, "daily_at": "07:00", "daily_task": "Digest."})

	form["monthly_budget"], form["daily_at"] = nil, ""
	c.ActingAs(owner).PutJSON(fmt.Sprintf("/agents/%d", agent.ID), form).AssertRedirect(fmt.Sprintf("/agents/%d", agent.ID))
	c.AssertDatabaseHas("agents", db.Values{"id": agent.ID, "monthly_budget_cents": nil, "daily_at": nil})
}

func ask(t *testing.T, c *laraveltest.Client, agent agents.Agent, task string, by *models.User) {
	t.Helper()
	if _, err := agents.Ask(c.Context(), agent, task, &by.ID); err != nil {
		t.Fatal(err)
	}
}
