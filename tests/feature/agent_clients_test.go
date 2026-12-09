package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/agents"
	"tradehall/modules/support"
	"tradehall/tests"
)

func TestAnAgentCanBeKeptToItsAssignedClients(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	owner := tests.Owner(c)
	role := tests.StaffWith(c, "clients.view", "support.tickets.view", "support.tickets.manage").RoleID
	mine := tests.Client(c)
	theirs := tests.Client(c)
	brand := models.Client{Name: "Sub-brand", ParentID: &mine.ID}
	if err := model.Create(ctx, &brand); err != nil {
		t.Fatal(err)
	}
	myTicket, err := support.OpenTicket(ctx, brand.ID, tests.ContactOf(c, &brand), "Printer", "Jammed.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	theirTicket, err := support.OpenTicket(ctx, theirs.ID, tests.ContactOf(c, theirs), "Wi-Fi", "Down.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	form := map[string]any{
		"name": "Help desk", "role_id": *role, "model": "claude-opus-5-5", "effort": "medium",
		"instructions": "Triage.", "active": true, "assigned_clients_only": true,
	}
	c.ActingAs(owner).PostJSON("/agents", form).AssertInvalid("client_ids")

	form["client_ids"] = []int64{mine.ID}
	c.ActingAs(owner).PostJSON("/agents", form).AssertRedirectContains("/agents/")
	agent, err := model.Query[agents.Agent]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("client_staff", db.Values{"client_id": mine.ID, "user_id": agent.UserID})
	c.AssertDatabaseHas("activities", db.Values{"client_id": mine.ID, "description": "Assigned Help desk"})
	tests.Page(c.ActingAs(owner).Get("/agents/"+itoa(agent.ID)), "Agents/Show").AssertProp("clients", "Only "+mine.Name)
	tests.Page(c.ActingAs(owner).Get("/agents/"+itoa(agent.ID)+"/edit"), "Agents/Form").
		AssertProp("assigned_clients_only", true).
		AssertProp("client_ids.0", float64(mine.ID))

	account := func() *models.User {
		user, err := model.Find[models.User](ctx, agent.UserID)
		if err != nil {
			t.Fatal(err)
		}
		return &user
	}
	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, account(), tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}

	listed, err := call("support_list_tickets", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if tickets := listed.(map[string]any)["tickets"].([]support.Ticket); len(tickets) != 1 || tickets[0].ID != myTicket.ID {
		t.Errorf("a kept agent's support_list_tickets found %v", tickets)
	}
	if _, err := call("support_get_ticket", map[string]any{"ticket_id": theirTicket.ID}); err == nil {
		t.Error("a kept agent should not find another client's ticket")
	}
	if _, err := call("support_reply", map[string]any{"ticket_id": theirTicket.ID, "body": "On it."}); err == nil {
		t.Error("a kept agent should not reply on another client's ticket")
	}
	if _, err := call("clients_get", map[string]any{"client_id": theirs.ID}); err == nil {
		t.Error("a kept agent should not find a client it isn't assigned to")
	}
	if _, err := call("clients_get", map[string]any{"client_id": brand.ID}); err != nil {
		t.Errorf("its assignment covers sub-brands: %v", err)
	}

	form["assigned_clients_only"] = false
	c.ActingAs(owner).PutJSON("/agents/"+itoa(agent.ID), form).AssertRedirectContains("/agents/")
	if !account().IsStaff() || account().AssignedClientsOnly {
		t.Fatal("the agent should work for any client its role allows again")
	}
	c.AssertDatabaseHas("client_staff", db.Values{"client_id": mine.ID, "user_id": agent.UserID})
	if _, err := call("support_get_ticket", map[string]any{"ticket_id": theirTicket.ID}); err != nil {
		t.Errorf("its role reaches every client again: %v", err)
	}

	form["client_ids"] = []int64{}
	c.ActingAs(owner).PutJSON("/agents/"+itoa(agent.ID), form).AssertRedirectContains("/agents/")
	c.AssertDatabaseMissing("client_staff", db.Values{"user_id": agent.UserID})
	c.AssertDatabaseHas("activities", db.Values{"client_id": mine.ID, "description": "Unassigned Help desk"})
}
