package feature_test

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/models"
	"tradehall/modules/agents"
	"tradehall/modules/support"
	"tradehall/tests"
)

const claudeAPI = "api.anthropic.com/*"

var withClaude = laraveltest.Env(map[string]string{"ANTHROPIC_API_KEY": "sk-ant-test"})

func toolUse(calls ...map[string]any) httpclienttest.Response {
	content := []map[string]any{}
	for i, call := range calls {
		content = append(content, map[string]any{"type": "tool_use", "id": fmt.Sprintf("toolu_%d", i), "name": call["name"], "input": call["input"]})
	}

	return httpclienttest.JSON(map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content": content, "stop_reason": "tool_use",
		"usage": map[string]int{"input_tokens": 900, "output_tokens": 120},
	})
}

func finished(text string) httpclienttest.Response {
	return httpclienttest.JSON(map[string]any{
		"id": "msg_2", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content":     []map[string]string{{"type": "text", "text": text}},
		"stop_reason": "end_turn",
		"usage":       map[string]int{"input_tokens": 1200, "output_tokens": 80},
	})
}

func sentMessages(req *httpclienttest.Request) []any {
	messages, _ := req.Data()["messages"].([]any)
	return messages
}

// idInTask is the first number after "key": in the opening message, such as the ticket ID a
// signal sends.
func idInTask(req *httpclienttest.Request, key string) int64 {
	first, _ := sentMessages(req)[0].(map[string]any)
	task, _ := first["content"].(string)
	match := regexp.MustCompile(`"` + key + `":(\d+)`).FindStringSubmatch(task)
	if match == nil {
		return 0
	}
	id, _ := strconv.ParseInt(match[1], 10, 64)

	return id
}

func agentWith(t *testing.T, c *laraveltest.Client, permissions []string, toolset []agents.AgentTool, signals []string, intakeKey *string) agents.Agent {
	t.Helper()

	account := tests.StaffWith(c, permissions...)
	agent := agents.Agent{
		Name: "Support triage", UserID: account.ID, Model: "claude-opus-5-5", Effort: "medium",
		Instructions: "Triage tickets.", Tools: db.NewJSON(toolset), Signals: db.NewJSON(signals),
		IntakeKey: intakeKey, Active: true,
	}
	if err := model.Create(c.Context(), &agent); err != nil {
		t.Fatal(err)
	}

	return agent
}

func TestANewTicketStartsTriageAndHoldsTheReplyForApproval(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c,
		[]string{"support.tickets.view", "support.tickets.manage", "clients.view"},
		[]agents.AgentTool{{Name: "support_get_ticket"}, {Name: "support_update_ticket"}, {Name: "support_reply", Approval: true}},
		[]string{"support.ticket_opened"}, nil)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)

	claude := httpclienttest.New(c).Respond(claudeAPI, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if len(sentMessages(req)) > 1 {
			return finished("Set priority to high and drafted a reply for approval.")
		}
		id := idInTask(req, "ticket_id")

		return toolUse(
			map[string]any{"name": "support_get_ticket", "input": map[string]any{"ticket_id": id}},
			map[string]any{"name": "support_update_ticket", "input": map[string]any{"ticket_id": id, "priority": "high"}},
			map[string]any{"name": "support_reply", "input": map[string]any{"ticket_id": id, "body": "We're on it. Can you send a photo of the error?"}},
		)
	}))

	c.ActingAs(contact).Post("/portal/tickets", url.Values{
		"subject": {"Can't print"}, "body": {"The office printer shows an error."}, "priority": {"normal"},
	}).AssertRedirectContains("/portal/tickets/")

	ticket, err := model.Query[support.Ticket]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	run, err := model.Query[agents.AgentRun]().WhereEq("agent_id", agent.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	if run.Status != agents.Completed || run.Output == nil || *run.Output != "Set priority to high and drafted a reply for approval." {
		t.Errorf("the run is %q with output %v", run.Status, run.Output)
	}
	if run.SignalKey == nil || *run.SignalKey != "support.ticket_opened" || run.InputTokens != 2100 {
		t.Errorf("the run's signal is %v and input tokens %d", run.SignalKey, run.InputTokens)
	}
	if updated, _ := model.Find[support.Ticket](c.Context(), ticket.ID); updated.Priority != support.High {
		t.Errorf("the ticket's priority is %q, want high", updated.Priority)
	}

	claude.AssertSent(func(req *httpclienttest.Request) bool {
		tools, _ := req.Data()["tools"].([]any)
		return req.HasHeader("anthropic-version", "2026-10-21") && req.HasHeader("x-api-key", "sk-ant-test") &&
			req.Data()["model"] == "claude-opus-5-5" && req.Data()["fallbacks"] == "default" && len(tools) == 3
	})
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		messages := sentMessages(req)
		if len(messages) != 3 {
			return false
		}
		results, _ := messages[2].(map[string]any)["content"].([]any)
		return len(results) == 3
	})

	c.AssertDatabaseCount("ticket_replies", 1)
	action, err := model.Query[agents.AgentAction]().WhereEq("agent_run_id", run.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if action.Tool != "support_reply" || action.Status != agents.Pending {
		t.Fatalf("the queued action is %s, %q", action.Tool, action.Status)
	}

	owner := tests.Owner(c)
	c.ActingAs(owner).From("/agents").PostJSON(fmt.Sprintf("/agents/actions/%d/decision", action.ID), map[string]bool{"approve": true}).
		AssertRedirect("/agents")

	c.AssertDatabaseHas("agent_actions", db.Values{"id": action.ID, "status": agents.Done})
	c.AssertDatabaseHas("ticket_replies", db.Values{"ticket_id": ticket.ID, "user_id": agent.UserID, "internal": false})

	c.AssertDatabaseHas("audit_log", db.Values{"action": "agent.action_approved", "user_id": owner.ID, "subject_id": action.ID})
	c.AssertDatabaseHas("audit_log", db.Values{"action": "tool.called", "via": "agent", "user_id": agent.UserID, "tool": "support_update_ticket"})
	c.AssertDatabaseHas("audit_log", db.Values{"action": "tool.called", "via": "agent", "user_id": agent.UserID, "tool": "support_reply"})
}

func TestAnAgentOnlyGetsToolsItsRolePermits(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c,
		[]string{"support.tickets.view"},
		[]agents.AgentTool{{Name: "support_get_ticket"}, {Name: "support_reply"}},
		nil, nil)
	claude := httpclienttest.New(c).Respond(claudeAPI, finished("Read it."))

	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/agents/%d/runs", agent.ID), map[string]string{"input": "Look at ticket 1."}).
		AssertRedirectContains("/agent-runs/")

	claude.AssertSent(func(req *httpclienttest.Request) bool {
		tools, _ := req.Data()["tools"].([]any)
		return len(tools) == 1 && tools[0].(map[string]any)["name"] == "support_get_ticket"
	})
}

func TestTheIntakeFormAddsTheClientAndOpensATicket(t *testing.T) {
	c := tests.New(t, withClaude)
	key := "intake-key-123"
	agent := agentWith(t, c,
		[]string{"clients.view", "clients.manage", "support.tickets.manage"},
		[]agents.AgentTool{{Name: "clients_search"}, {Name: "clients_create"}, {Name: "support_open_ticket"}},
		nil, &key)

	httpclienttest.New(c).Respond(claudeAPI, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		switch messages := sentMessages(req); len(messages) {
		case 1:
			return toolUse(map[string]any{"name": "clients_create", "input": map[string]any{"name": "Harbor Dental", "email": "front@harbor.test"}})
		case 3:
			// The new client's ID comes back in the tool result.
			created := regexp.MustCompile(`\\?"id\\?":(\d+)`).FindStringSubmatch(fmt.Sprint(messages[2]))
			id, _ := strconv.ParseInt(created[1], 10, 64)
			return toolUse(map[string]any{"name": "support_open_ticket", "input": map[string]any{
				"client_id": id, "subject": "New patient Wi-Fi", "body": "Wants guest Wi-Fi.", "priority": "normal",
			}})
		default:
			return finished("Added Harbor Dental and opened a ticket.")
		}
	}))

	c.PostBody("/intake/"+key, "application/x-www-form-urlencoded", []byte(url.Values{
		"name": {"Dana"}, "email": {"front@harbor.test"}, "company": {"Harbor Dental"}, "message": {"We need guest Wi-Fi."},
	}.Encode())).AssertAccepted()

	ticket, err := model.Query[support.Ticket]().First(c.Context())
	if err != nil {
		run, _ := model.Query[agents.AgentRun]().First(c.Context())
		t.Fatalf("%v; run %q, output %v, error %v, transcript %s", err, run.Status, deref(run.Output), deref(run.Error), run.Transcript.V)
	}
	if ticket.UserID != agent.UserID {
		t.Errorf("the ticket was opened by user %d, want the agent's account %d", ticket.UserID, agent.UserID)
	}
	c.AssertDatabaseCount("agent_runs", 1)

	c.PostJSON("/intake/"+key, map[string]string{"name": "Dana"}).AssertStatus(422)
	c.PostJSON("/intake/wrong-key", map[string]string{"message": "Hi", "email": "a@b.test"}).AssertNotFound()
}

func TestAFailedAPICallFailsTheRun(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c, []string{"support.tickets.view"}, nil, nil, nil)
	httpclienttest.New(c).Respond(claudeAPI, httpclienttest.JSON(map[string]any{
		"type": "error", "error": map[string]string{"type": "overloaded_error", "message": "Overloaded"},
	}).WithStatus(529))

	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/agents/%d/runs", agent.ID), map[string]string{"input": "Summarize."})

	run, err := model.Query[agents.AgentRun]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != agents.RunFailed || run.Error == nil || !strings.Contains(*run.Error, "Overloaded") {
		t.Errorf("the run is %q with error %v", run.Status, run.Error)
	}
}

func TestStaffSetUpAgentsWithTheirOwnAccount(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	role := models.Role{Name: "Support agent"}
	if err := model.Create(c.Context(), &role); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).PostJSON("/agents", map[string]any{
		"name": "Front desk", "role_id": role.ID, "model": "claude-opus-5-5", "effort": "medium",
		"instructions": "Triage.", "intake": true, "active": true,
		"tools": []map[string]any{{"name": "support_get_ticket", "approval": true}, {"name": "support_reply", "approval": true}},
	}).AssertRedirectContains("/agents/")

	agent, err := model.Query[agents.Agent]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	account, err := model.Find[models.User](c.Context(), agent.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if account.RoleID == nil || *account.RoleID != role.ID || !account.IsStaff() || agent.IntakeKey == nil {
		t.Errorf("the agent's account has role %v and intake key %v", account.RoleID, agent.IntakeKey)
	}
	// Reading a ticket changes nothing, so it never waits for approval.
	if agent.Tools.V[0].Approval || !agent.Tools.V[1].Approval {
		t.Errorf("tool approvals are %+v", agent.Tools.V)
	}

	c.ActingAs(owner).PostJSON("/agents", map[string]any{
		"name": "Bad", "role_id": role.ID, "model": "claude-opus-5-5", "effort": "medium", "instructions": "x",
		"tools": []map[string]any{{"name": "nope_tool"}},
	}).AssertInvalid("tools")

	c.ActingAs(tests.StaffWith(c, "support.tickets.view")).Get("/agents").AssertForbidden()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestARunShowsTheAgentsMarkdownAsSafeHTML(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c, []string{"support.tickets.view"}, []agents.AgentTool{{Name: "support_get_ticket"}}, nil, nil)
	answer := "## Overdue\n\n**3 invoices**\n\n| Client | Amount |\n|---|---|\n| Bakery | $850 |\n\n" +
		"<script>alert(1)</script> [pay](javascript:alert(1))"
	httpclienttest.New(c).Respond(claudeAPI, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if len(sentMessages(req)) == 1 {
			return toolUse(map[string]any{"name": "support_get_ticket", "input": map[string]any{"ticket_id": 1}})
		}
		return finished(answer)
	}))
	owner := tests.Owner(c)

	c.ActingAs(owner).PostJSON(fmt.Sprintf("/agents/%d/runs", agent.ID), map[string]string{"input": "Check invoices."}).
		AssertRedirectContains("/agent-runs/")
	run, err := model.Query[agents.AgentRun]().WhereEq("agent_id", agent.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	tests.Page(c.ActingAs(owner).Get(fmt.Sprintf("/agent-runs/%d", run.ID)).AssertOK(), "Agents/Run").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("output_html", func(html string) bool {
				return strings.Contains(html, "<h2>Overdue</h2>") && strings.Contains(html, "<strong>3 invoices</strong>") &&
					strings.Contains(html, "<table>") && !strings.Contains(html, "<script") && !strings.Contains(html, "javascript:")
			})
			// The final answer shows once, as the summary, so the steps are the tool call and its result.
			props.Count("steps", 2)
			props.Equals("steps.0.type", "tool_use")
			props.Equals("steps.1.type", "tool_result")
		})
}
