package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/tools"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
	"tradehall/modules/projects"
	"tradehall/modules/proposals"
	"tradehall/modules/support"
	"tradehall/tests"
)

func TestTicketsFollowAssignedClients(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "support.tickets.view", "support.tickets.manage")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	ctx := c.Context()
	contact := tests.ContactOf(c, mine)
	other := tests.ContactOf(c, theirs)
	myTicket, err := support.OpenTicket(ctx, mine.ID, contact, "Printer", "Jammed.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	theirTicket, err := support.OpenTicket(ctx, theirs.ID, other, "Wi-Fi", "Down.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(tech).Get("/tickets").AssertOK().
		AssertProp("tickets.0.id", float64(myTicket.ID)).
		AssertPropMissing("tickets.1")
	c.ActingAs(tech).Get("/tickets/" + itoa(myTicket.ID)).AssertOK()
	c.ActingAs(tech).Get("/tickets/" + itoa(theirTicket.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/search?q=Wi-Fi").AssertJSONPath("results", []any{})
	c.ActingAs(tech).Post("/tickets", url.Values{
		"client_id": {itoa(theirs.ID)}, "subject": {"Hello"}, "body": {"Hi."}, "priority": {"normal"},
	}).AssertInvalid("client_id")

	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, tech, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}
	listed, err := call("support_list_tickets", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if tickets := listed.(map[string]any)["tickets"].([]support.Ticket); len(tickets) != 1 || tickets[0].ID != myTicket.ID {
		t.Errorf("support_list_tickets found %v", tickets)
	}
	if _, err := call("support_get_ticket", map[string]any{"ticket_id": theirTicket.ID}); err == nil {
		t.Error("support_get_ticket should not find a ticket for a client they aren't assigned to")
	}
	if _, err := call("support_reply", map[string]any{"ticket_id": theirTicket.ID, "body": "On it."}); err == nil {
		t.Error("support_reply should not reach a ticket for a client they aren't assigned to")
	}
	if _, err := call("support_open_ticket", map[string]any{"client_id": theirs.ID, "subject": "Hi", "body": "Hi."}); err == nil {
		t.Error("support_open_ticket should not open a ticket for a client they aren't assigned to")
	}

	c.ActingAs(owner).Get("/tickets").AssertProp("tickets.1.id", float64(myTicket.ID))
}

func TestInvoicesFollowAssignedClients(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "invoicing.invoices.view", "invoicing.invoices.manage")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	ctx := c.Context()
	myInvoice := issue(t, c, mine)
	theirInvoice := issue(t, c, theirs)

	c.ActingAs(tech).Get("/invoices").AssertOK().
		AssertProp("invoices.0.id", float64(myInvoice.ID)).
		AssertPropMissing("invoices.1").
		AssertProp("outstanding", "190.00")
	c.ActingAs(tech).Get("/invoices/" + itoa(myInvoice.ID)).AssertOK()
	c.ActingAs(tech).Get("/invoices/" + itoa(theirInvoice.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID) + "/invoices").AssertNotFound()
	c.ActingAs(tech).Get("/search?q="+url.QueryEscape(theirInvoice.Number)).AssertJSONPath("results", []any{})
	c.ActingAs(tech).PostJSON("/invoices", map[string]any{
		"client_id": theirs.ID, "issued_on": "2026-12-01", "due_on": "2026-12-31",
		"lines": []map[string]any{{"description": "Work", "quantity": "1", "unit_price": "10"}},
	}).AssertInvalid("client_id")

	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, tech, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}
	listed, err := call("invoicing_list_invoices", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if invoices := listed.(map[string]any)["invoices"].([]invoicing.Invoice); len(invoices) != 1 || invoices[0].ID != myInvoice.ID {
		t.Errorf("invoicing_list_invoices found %v", invoices)
	}
	if _, err := call("invoicing_get_invoice", map[string]any{"invoice_id": theirInvoice.ID}); err == nil {
		t.Error("invoicing_get_invoice should not find another client's invoice")
	}
	if _, err := call("invoicing_void_invoice", map[string]any{"invoice_id": theirInvoice.ID}); err == nil {
		t.Error("invoicing_void_invoice should not reach another client's invoice")
	}
	still, err := model.Find[invoicing.Invoice](ctx, theirInvoice.ID)
	if err != nil || still.Status != invoicing.Open {
		t.Errorf("their invoice is %v (%v)", still.Status, err)
	}
}

func TestProjectsProposalsAndContractsFollowAssignedClients(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner,
		"projects.projects.view", "projects.projects.manage",
		"proposals.proposals.view", "proposals.proposals.manage",
		"contracts.contracts.view", "contracts.contracts.manage")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	ctx := c.Context()

	myProject := projects.Project{ClientID: mine.ID, Name: "Office move"}
	theirProject := projects.Project{ClientID: theirs.ID, Name: "Firewall swap"}
	for _, project := range []*projects.Project{&myProject, &theirProject} {
		if err := projects.CreateProject(ctx, project); err != nil {
			t.Fatal(err)
		}
	}
	myContract, err := contracts.CreateDraft(ctx, mine.ID, "Managed services", "Terms.")
	if err != nil {
		t.Fatal(err)
	}
	theirContract, err := contracts.CreateDraft(ctx, theirs.ID, "Camera install", "Terms.")
	if err != nil {
		t.Fatal(err)
	}
	var myProposal, theirProposal proposals.Proposal
	for _, draft := range []struct {
		proposal *proposals.Proposal
		client   int64
		title    string
	}{{&myProposal, mine.ID, "Network refresh"}, {&theirProposal, theirs.ID, "Door access"}} {
		if err := proposals.Save(ctx, draft.proposal, proposals.Content{ClientID: draft.client, Title: draft.title, Body: "Scope.", ExpiresOn: date.Today(ctx).AddDays(30)}); err != nil {
			t.Fatal(err)
		}
	}

	as := c.ActingAs(tech)
	as.Get("/projects").AssertOK().AssertProp("projects.0.id", float64(myProject.ID)).AssertPropMissing("projects.1")
	as.Get("/projects/" + itoa(myProject.ID)).AssertOK()
	as.Get("/projects/" + itoa(theirProject.ID)).AssertNotFound()
	as.Post("/projects/"+itoa(theirProject.ID)+"/tasks", url.Values{"title": {"Run cable"}}).AssertNotFound()
	as.Post("/projects", url.Values{"client_id": {itoa(theirs.ID)}, "name": {"Sneaky"}}).AssertInvalid("client_id")

	as.Get("/proposals").AssertOK().AssertProp("proposals.0.id", float64(myProposal.ID)).AssertPropMissing("proposals.1")
	as.Get("/proposals/" + itoa(myProposal.ID)).AssertOK()
	as.Get("/proposals/" + itoa(theirProposal.ID)).AssertNotFound()
	as.Get("/clients/" + itoa(theirs.ID) + "/proposals").AssertNotFound()
	as.Get("/clients/" + itoa(theirs.ID) + "/projects").AssertNotFound()
	as.Get("/clients/" + itoa(theirs.ID) + "/contracts").AssertNotFound()

	as.Get("/contracts").AssertOK().AssertProp("contracts.0.id", float64(myContract.ID)).AssertPropMissing("contracts.1")
	as.Get("/contracts/" + itoa(myContract.ID)).AssertOK()
	as.Get("/contracts/" + itoa(theirContract.ID)).AssertNotFound()
	as.Post("/contracts", url.Values{"client_id": {itoa(theirs.ID)}, "title": {"Sneaky"}, "body": {"Terms."}}).AssertInvalid("client_id")

	for _, q := range []string{"Firewall", "Camera", "Door"} {
		as.Get("/search?q="+q).AssertJSONPath("results", []any{})
	}

	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (map[string][]map[string]any, error) {
		encoded, _ := json.Marshal(input)
		result, err := registry.Call(ctx, tech, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
		if err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(result)
		var listed map[string][]map[string]any
		_ = json.Unmarshal(raw, &listed)
		return listed, nil
	}
	for tool, want := range map[string]int64{"projects_list": myProject.ID, "proposals_list": myProposal.ID, "contracts_list": myContract.ID} {
		listed, err := call(tool, map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		for _, records := range listed {
			if len(records) != 1 || int64(records[0]["id"].(float64)) != want {
				t.Errorf("%s found %v", tool, records)
			}
		}
	}
	refused := map[string]map[string]any{
		"projects_get":    {"project_id": theirProject.ID},
		"projects_create": {"client_id": theirs.ID, "name": "Sneaky"},
		"proposals_get":   {"proposal_id": theirProposal.ID},
		"proposals_draft": {"client_id": theirs.ID, "title": "Sneaky", "body": "Scope."},
		"contracts_get":   {"contract_id": theirContract.ID},
		"contracts_draft": {"client_id": theirs.ID, "title": "Sneaky", "body": "Terms."},
	}
	for tool, input := range refused {
		if _, err := call(tool, input); err == nil {
			t.Errorf("%s should refuse a client they aren't assigned to", tool)
		}
	}
}
