package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/modules/agents"
	"tradehall/tests"
)

func TestAnAgentsPersonalityShapesHowItWrites(t *testing.T) {
	c := tests.New(t, withClaude)
	owner := tests.Owner(c)
	role := models.Role{Name: "Support agent"}
	if err := model.Create(c.Context(), &role); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).PostJSON("/agents", map[string]any{
		"name": "Sam", "role_id": role.ID, "model": "claude-opus-5-5", "effort": "medium",
		"instructions": "Help the staff.", "active": true,
		"personality": map[string]string{
			"tone": "casual", "length": "brief", "sign_off": "Sam, Support team", "notes": "Calls clients by their first name.",
		},
	}).AssertRedirectContains("/agents/")

	agent, err := model.Query[agents.Agent]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := agent.Personality.V; got.Tone != "casual" || got.Length != "brief" || got.SignOff != "Sam, Support team" {
		t.Fatalf("the personality saved is %+v", got)
	}

	claude := httpclienttest.New(c).Respond(claudeAPI, finished("Done."))
	if _, err := agents.Ask(c.Context(), agent, "Say hello.", &owner.ID); err != nil {
		t.Fatal(err)
	}
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		system, _ := req.Data()["system"].(string)
		return strings.Contains(system, "You are Sam") && strings.Contains(system, "Relaxed and conversational") &&
			strings.Contains(system, "a few sentences at most") && strings.Contains(system, "sign off as: Sam, Support team") &&
			strings.Contains(system, "Calls clients by their first name.") && strings.Contains(system, "you're an AI assistant")
	})

	c.ActingAs(owner).PutJSON(fmt.Sprintf("/agents/%d", agent.ID), map[string]any{
		"name": "Sam", "role_id": role.ID, "model": "claude-opus-5-5", "effort": "medium", "instructions": "x",
		"personality": map[string]string{"tone": "grumpy"},
	}).AssertInvalid("personality.tone")
}

func TestAnAgentWithoutAPersonalityKeepsItsPrompt(t *testing.T) {
	c := tests.New(t, withClaude)
	agent := agentWith(t, c, []string{"clients.view"}, []agents.AgentTool{}, []string{}, nil)

	claude := httpclienttest.New(c).Respond(claudeAPI, finished("Done."))
	if _, err := agents.Ask(c.Context(), agent, "Say hello.", nil); err != nil {
		t.Fatal(err)
	}
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		system, _ := req.Data()["system"].(string)
		return system != "" && !strings.Contains(system, "How you come across")
	})
}
