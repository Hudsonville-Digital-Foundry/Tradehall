package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/modules/agents"
	"tradehall/modules/chat"
	"tradehall/modules/support"
	"tradehall/tests"
)

func threadOf(t *testing.T, c *laraveltest.Client) chat.Thread {
	t.Helper()

	thread, err := model.Query[chat.Thread]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return thread
}

func chatBadge(t *testing.T, c *laraveltest.Client, person *models.User) (bool, int) {
	t.Helper()

	navigation := c.ActingAs(person).Get("/").AssertOK().Prop[[]core.NavItem]("navigation")
	i := slices.IndexFunc(navigation, func(item core.NavItem) bool { return item.Href == "/chat" })
	if i < 0 {
		return false, 0
	}

	return true, navigation[i].Badge
}

// chatAgent is an agent whose account carries its name, as agents.Create makes them.
func chatAgent(t *testing.T, c *laraveltest.Client, permissions []string, toolset []agents.AgentTool) agents.Agent {
	t.Helper()

	agent := agentWith(t, c, permissions, toolset, nil, nil)
	_, err := model.Query[models.User]().WhereEq("id", agent.UserID).Update(c.Context(), db.Values{"name": agent.Name})
	if err != nil {
		t.Fatal(err)
	}

	return agent
}

func systemPrompt(req *httpclienttest.Request) string {
	system, _ := req.Data()["system"].(string)
	return system
}

func firstMessage(req *httpclienttest.Request) string {
	first, _ := sentMessages(req)[0].(map[string]any)
	task, _ := first["content"].(string)
	return task
}

func TestStaffStartAChatWithAnAgentAndItAnswers(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := chatAgent(t, c, []string{"support.tickets.view"}, []agents.AgentTool{{Name: "support_list_tickets"}})
	owner := tests.Owner(c)
	claude := httpclienttest.New(c).Respond(claudeAPI, finished("Nothing is overdue. Two tickets are waiting on clients."))

	c.ActingAs(owner).PostJSON("/chat", map[string]any{"agent_id": agent.UserID, "body": "What needs attention today?"}).
		AssertRedirectContains("/chat/")
	thread := threadOf(t, c)

	page := c.ActingAs(owner).Get(fmt.Sprintf("/chat/%d", thread.ID)).AssertOK()
	tests.Page(page, "Chat/Show").
		AssertProp("messages.0.body", "What needs attention today?").
		AssertProp("messages.0.mine", true).
		AssertProp("messages.1.body", "Nothing is overdue. Two tickets are waiting on clients.").
		AssertProp("messages.1.author.is_agent", true).
		AssertProp("messages.1.html", "<p>Nothing is overdue. Two tickets are waiting on clients.</p>\n").
		AssertProp("messages.0.html", "<p>What needs attention today?</p>\n").
		AssertProp("working", []string{})

	claude.AssertSentCount(1)
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(systemPrompt(req), "chat thread") &&
			strings.Contains(firstMessage(req), owner.Name+": What needs attention today?")
	})

	run, err := model.Query[agents.AgentRun]().WhereEq("agent_id", agent.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if run.Trigger != agents.Chat || run.Status != agents.Completed || run.StartedBy == nil || *run.StartedBy != owner.ID {
		t.Errorf("the run is a %q run, %q, started by %v", run.Trigger, run.Status, run.StartedBy)
	}
}

func TestAnAgentWaitsInTheChatForAPersonToApproveAChange(t *testing.T) {
	c := tests.New(t, withClaude)
	_, _, ticket := openTicket(t, c)
	agent := chatAgent(t, c,
		[]string{"support.tickets.view", "support.tickets.manage"},
		[]agents.AgentTool{{Name: "support_update_ticket", Approval: true}})
	owner := tests.Owner(c)
	helper := tests.StaffWith(c, chat.UsePermission)

	claude := httpclienttest.New(c).Respond(claudeAPI, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if len(sentMessages(req)) > 1 {
			return finished("Done: the ticket is now high priority.")
		}

		return toolUse(map[string]any{"name": "support_update_ticket", "input": map[string]any{"ticket_id": ticket.ID, "priority": "high"}})
	}))

	c.ActingAs(owner).PostJSON("/chat", map[string]any{
		"agent_id": agent.UserID, "user_ids": []int64{helper.ID}, "body": "Bump the Wi-Fi ticket to high.",
	}).AssertRedirectContains("/chat/")
	thread := threadOf(t, c)
	path := fmt.Sprintf("/chat/%d", thread.ID)

	run, _ := model.Query[agents.AgentRun]().WhereEq("agent_id", agent.ID).First(c.Context())
	if run.Status != agents.Waiting {
		t.Fatalf("the run is %q, want waiting", run.Status)
	}
	if ticket, _ := model.Find[support.Ticket](c.Context(), ticket.ID); ticket.Priority != support.Normal {
		t.Errorf("the ticket changed to %q before anyone approved", ticket.Priority)
	}

	page := c.ActingAs(owner).Get(path).AssertOK()
	tests.Page(page, "Chat/Show").
		AssertProp("messages.1.kind", "approval").
		AssertProp("messages.1.body", "Update a ticket").
		AssertProp("messages.1.approval.status", "pending").
		AssertProp("messages.1.approval.can_decide", true).
		AssertProp("working", []string{})
	actionID := page.Prop[int64]("messages.1.approval.id")

	c.ActingAs(helper).Get(path).AssertOK().AssertProp("messages.1.approval.can_decide", false)
	c.ActingAs(helper).From(path).PostJSON(fmt.Sprintf("%s/approvals/%d", path, actionID), map[string]bool{"approve": true}).
		AssertForbidden()

	c.ActingAs(owner).From(path).PostJSON(fmt.Sprintf("%s/approvals/%d", path, actionID), map[string]bool{"approve": true}).
		AssertRedirect(path)

	if ticket, _ := model.Find[support.Ticket](c.Context(), ticket.ID); ticket.Priority != support.High {
		t.Errorf("the ticket's priority is %q after approval, want high", ticket.Priority)
	}
	run, _ = model.Find[agents.AgentRun](c.Context(), run.ID)
	if run.Status != agents.Completed {
		t.Errorf("the run is %q after approval, want completed", run.Status)
	}

	tests.Page(c.ActingAs(owner).Get(path).AssertOK(), "Chat/Show").
		AssertProp("messages.1.approval.status", "done").
		AssertProp("messages.1.approval.decided_by", owner.Name).
		AssertProp("messages.2.body", "Done: the ticket is now high priority.").
		AssertProp("working", []string{})

	claude.AssertSentCount(2)
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		messages := sentMessages(req)
		if len(messages) != 3 {
			return false
		}
		results, _ := messages[2].(map[string]any)["content"].([]any)
		result, _ := results[0].(map[string]any)
		content, _ := result["content"].(string)
		return result["is_error"] == false && strings.Contains(content, "high")
	})
}

func TestDecliningARequestTellsTheAgentItDidntHappen(t *testing.T) {
	c := tests.New(t, withClaude)
	_, _, ticket := openTicket(t, c)
	agent := chatAgent(t, c,
		[]string{"support.tickets.view", "support.tickets.manage"},
		[]agents.AgentTool{{Name: "support_update_ticket", Approval: true}})
	owner := tests.Owner(c)

	claude := httpclienttest.New(c).Respond(claudeAPI, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		if len(sentMessages(req)) > 1 {
			return finished("Understood, I left it alone.")
		}

		return toolUse(map[string]any{"name": "support_update_ticket", "input": map[string]any{"ticket_id": ticket.ID, "status": "closed"}})
	}))

	c.ActingAs(owner).PostJSON("/chat", map[string]any{"agent_id": agent.UserID, "body": "Close the Wi-Fi ticket."})
	thread := threadOf(t, c)
	path := fmt.Sprintf("/chat/%d", thread.ID)
	actionID := c.ActingAs(owner).Get(path).Prop[int64]("messages.1.approval.id")

	c.ActingAs(owner).From(path).PostJSON(fmt.Sprintf("%s/approvals/%d", path, actionID), map[string]bool{"approve": false}).
		AssertRedirect(path)

	if ticketStatus(t, c, ticket.ID) != support.StatusOpen {
		t.Error("a declined request changed the ticket")
	}
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		messages := sentMessages(req)
		if len(messages) != 3 {
			return false
		}
		results, _ := messages[2].(map[string]any)["content"].([]any)
		result, _ := results[0].(map[string]any)
		content, _ := result["content"].(string)
		return strings.Contains(content, owner.Name+" declined this action")
	})
	c.ActingAs(owner).Get(path).AssertProp("messages.1.approval.status", "rejected").
		AssertProp("messages.2.body", "Understood, I left it alone.")
}

func TestStaffChatWithEachOtherAndSeeWhatsUnread(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	bob := tests.StaffWith(c, chat.UsePermission)
	outsider := tests.StaffWith(c, chat.UsePermission)
	noChat := tests.StaffWith(c, "clients.view")

	c.ActingAs(owner).PostJSON("/chat", map[string]any{
		"title": "Weekend on-call", "user_ids": []int64{bob.ID}, "body": "@" + bob.Name + " can you cover Saturday?",
	}).AssertRedirectContains("/chat/")
	thread := threadOf(t, c)
	path := fmt.Sprintf("/chat/%d", thread.ID)

	message, err := model.Query[chat.Message]().WhereEq("thread_id", thread.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(message.Mentions.V, []int64{bob.ID}) {
		t.Errorf("the message mentions %v, want Bob", message.Mentions.V)
	}

	if shown, badge := chatBadge(t, c, bob); !shown || badge != 1 {
		t.Errorf("Bob's chat entry shows %v with badge %d, want 1 unread", shown, badge)
	}
	if _, badge := chatBadge(t, c, owner); badge != 0 {
		t.Errorf("the owner's own message counts as unread: %d", badge)
	}

	tests.Page(c.ActingAs(bob).Get(path).AssertOK(), "Chat/Show").
		AssertProp("thread.title", "Weekend on-call").
		AssertProp("messages.0.author.name", owner.Name)
	if _, badge := chatBadge(t, c, bob); badge != 0 {
		t.Errorf("Bob still has %d unread after opening the thread", badge)
	}

	c.ActingAs(bob).From(path).PostJSON(path+"/messages", map[string]string{"body": "Yes, I've got it."}).AssertRedirect(path)
	c.ActingAs(owner).Get(path).AssertProp("messages.1.body", "Yes, I've got it.")

	c.ActingAs(outsider).Get(path).AssertNotFound()
	c.ActingAs(outsider).PostJSON(path+"/messages", map[string]string{"body": "Hi"}).AssertNotFound()
	c.ActingAs(noChat).Get("/chat").AssertForbidden()
	if shown, _ := chatBadge(t, c, noChat); shown {
		t.Error("someone without chat permission sees Chat in the menu")
	}

	c.ActingAs(owner).From(path).PostJSON(path+"/members", map[string]any{"user_ids": []int64{outsider.ID}}).AssertRedirect(path)
	c.ActingAs(outsider).Get(path).AssertOK().AssertProp("messages.2.body", owner.Name+" added "+outsider.Name+".")

	c.ActingAs(bob).Delete(fmt.Sprintf("%s/members/%d", path, outsider.ID)).AssertForbidden()
	c.ActingAs(outsider).Delete(fmt.Sprintf("%s/members/%d", path, outsider.ID)).AssertRedirect("/chat")
	c.ActingAs(outsider).Get(path).AssertNotFound()
}

func TestAnAgentInvitedToAThreadAnswersOnlyWhenMentioned(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := chatAgent(t, c, []string{"support.tickets.view"}, []agents.AgentTool{{Name: "support_list_tickets"}})
	owner := tests.Owner(c)
	bob := tests.StaffWith(c, chat.UsePermission)
	claude := httpclienttest.New(c).Respond(claudeAPI, finished("Here to help."))

	c.ActingAs(owner).PostJSON("/chat", map[string]any{"user_ids": []int64{bob.ID}, "body": "Morning."})
	thread := threadOf(t, c)
	path := fmt.Sprintf("/chat/%d", thread.ID)

	c.ActingAs(bob).From(path).PostJSON(path+"/members", map[string]any{"user_ids": []int64{agent.UserID}}).
		AssertUnprocessable()
	c.ActingAs(owner).From(path).PostJSON(path+"/members", map[string]any{"user_ids": []int64{agent.UserID}}).AssertRedirect(path)

	c.ActingAs(bob).From(path).PostJSON(path+"/messages", map[string]string{"body": "Anyone seen the printer ticket?"})
	claude.AssertNothingSent()

	c.ActingAs(bob).From(path).PostJSON(path+"/messages", map[string]string{"body": "@Support triage have you?"})
	claude.AssertSentCount(1)
	c.ActingAs(bob).Get(path).AssertProp("messages.4.body", "Here to help.")
}

func TestTheOwnerCanTurnChatOff(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).Get("/settings/chat").AssertOK()
	c.ActingAs(owner).From("/settings/chat").PutJSON("/settings/chat", map[string]bool{"enabled": false, "agents": false}).
		AssertRedirect("/settings/chat")

	c.ActingAs(owner).Get("/chat").AssertNotFound()
	if shown, _ := chatBadge(t, c, owner); shown {
		t.Error("Chat is still in the menu after the owner turned it off")
	}
	c.ActingAs(tests.StaffWith(c, chat.UsePermission)).Get("/settings/chat").AssertForbidden()
}
