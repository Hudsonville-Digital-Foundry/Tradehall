package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/agreements"
	"tradehall/modules/assessments"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
	"tradehall/modules/leads"
	"tradehall/modules/projects"
	"tradehall/modules/proposals"
	"tradehall/modules/support"
	"tradehall/tests"
)

// caller runs tools the way the MCP endpoint and agents do, permission checks included.
func caller(t *testing.T, c *laraveltest.Client) func(*models.User, string, map[string]any) (map[string]any, error) {
	registry := core.RegistryFrom(c.Context())

	return func(user *models.User, name string, arguments map[string]any) (map[string]any, error) {
		t.Helper()
		encoded, err := json.Marshal(arguments)
		if err != nil {
			t.Fatal(err)
		}
		result, err := registry.Call(c.Context(), user, name, tools.Invocation{Arguments: jsontext.Value(encoded)})
		if err != nil {
			return nil, err
		}
		// Round-trip through JSON, as a model sees it.
		encoded, err = json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}

		return decoded, nil
	}
}

// succeeded fails the test when a tool call failed, and returns its result.
func succeeded(t *testing.T) func(map[string]any, error) map[string]any {
	return func(result map[string]any, err error) map[string]any {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}

		return result
	}
}

func idOf(record any) int64 {
	return int64(record.(map[string]any)["id"].(float64))
}

func TestToolsManageAClientsContactsAndPortalAccess(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	sent := func() int { return len(mail.Emails()) + len(mail.QueuedEmails()) }
	call := caller(t, c)
	client := tests.Client(c)
	manager := tests.StaffWith(c, "clients.view", "clients.manage")
	admin := tests.StaffWith(c, "clients.view", "clients.manage", "users.manage")

	added := succeeded(t)(call(manager, "clients_add_contact", map[string]any{
		"client_id": client.ID, "name": "Todd Baker", "title": "Owner", "email": "Todd@TCB.test", "is_primary": true,
	}))
	todd := idOf(added["contact"])
	c.AssertDatabaseHas("client_contacts", db.Values{"id": todd, "email": "todd@tcb.test", "is_primary": true, "user_id": nil})
	mail.AssertNothingSent()

	if _, err := call(manager, "clients_add_contact", map[string]any{"client_id": client.ID, "name": "Amy", "email": "amy@tcb.test", "portal": true}); tools.KindOf(err) != tools.KindDenied {
		t.Errorf("portal access without users.manage: %v", err)
	}
	if _, err := call(admin, "clients_add_contact", map[string]any{"client_id": client.ID, "name": "No email", "portal": true}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("portal access without an email: %v", err)
	}

	updated := succeeded(t)(call(admin, "clients_update_contact", map[string]any{"contact_id": todd, "portal": true, "title": ""}))
	if updated["invited"] != true || updated["contact"].(map[string]any)["portal"] != true || updated["contact"].(map[string]any)["title"] != nil {
		t.Errorf("turning portal on returned %v", updated)
	}
	c.AssertDatabaseHas("users", db.Values{"email": "todd@tcb.test", "client_id": client.ID})
	if sent() != 1 {
		t.Errorf("sent %d emails, want the invitation", sent())
	}

	succeeded(t)(call(admin, "clients_invite_contact", map[string]any{"contact_id": todd}))
	if sent() != 2 {
		t.Errorf("sent %d emails, want a second invitation", sent())
	}

	listed := succeeded(t)(call(manager, "clients_list_contacts", map[string]any{"client_id": client.ID}))
	if contacts := listed["contacts"].([]any); len(contacts) != 1 || contacts[0].(map[string]any)["name"] != "Todd Baker" {
		t.Errorf("listed %v", listed)
	}

	if _, err := call(manager, "clients_remove_contact", map[string]any{"contact_id": todd}); tools.KindOf(err) != tools.KindDenied {
		t.Errorf("removing a portal contact without users.manage: %v", err)
	}
	succeeded(t)(call(admin, "clients_remove_contact", map[string]any{"contact_id": todd}))
	c.AssertDatabaseMissing("client_contacts", db.Values{"id": todd})
	account, err := model.Query[models.User]().WhereEq("email", "todd@tcb.test").First(c.Context())
	if err != nil || account.IsActive() {
		t.Errorf("the removed contact's login %+v, %v", account, err)
	}
}

func TestToolsMakeAClientASubBrand(t *testing.T) {
	c := tests.New(t)
	call := caller(t, c)
	manager := tests.StaffWith(c, "clients.view", "clients.manage")
	parent := tests.Client(c)

	created := succeeded(t)(call(manager, "clients_create", map[string]any{
		"name": "TCB Grandville", "parent_id": parent.ID, "contact": map[string]any{"name": "Jo Park", "email": "jo@tcb.test"},
	}))
	shop := idOf(created["client"])
	c.AssertDatabaseHas("clients", db.Values{"id": shop, "parent_id": parent.ID})
	c.AssertDatabaseHas("client_contacts", db.Values{"client_id": shop, "name": "Jo Park", "email": "jo@tcb.test", "is_primary": true, "is_billing": true, "user_id": nil})

	if _, err := call(manager, "clients_update", map[string]any{"client_id": parent.ID, "parent_id": shop}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("a parent under its own sub-brand: %v", err)
	}
	other := tests.Client(c)
	succeeded(t)(call(manager, "clients_update", map[string]any{"client_id": other.ID, "parent_id": parent.ID, "notes": "The Grandville shop."}))
	c.AssertDatabaseHas("clients", db.Values{"id": other.ID, "parent_id": parent.ID, "notes": "The Grandville shop.", "name": other.Name})

	succeeded(t)(call(manager, "clients_update", map[string]any{"client_id": other.ID, "parent_id": nil}))
	c.AssertDatabaseHas("clients", db.Values{"id": other.ID, "parent_id": nil})
}

func TestToolsListStaffAndIntegrations(t *testing.T) {
	c := tests.New(t)
	call := caller(t, c)
	staff := tests.StaffWith(c, "clients.view")
	tests.ContactOf(c, tests.Client(c))

	listed := succeeded(t)(call(staff, "users_list", nil))
	if people := listed["staff"].([]any); len(people) != 1 || idOf(people[0]) != staff.ID {
		t.Errorf("staff %v should leave out client contacts", people)
	}

	if _, err := call(staff, "integrations_list", nil); tools.KindOf(err) != tools.KindDenied {
		t.Errorf("integrations without permission: %v", err)
	}
	cards := succeeded(t)(call(tests.Owner(c), "integrations_list", nil))["integrations"].([]any)
	if len(cards) == 0 {
		t.Fatal("no integrations listed")
	}
	for _, card := range cards {
		if _, ok := card.(map[string]any)["connected"]; !ok {
			t.Errorf("card %v has no connected", card)
		}
	}
}

func TestToolsTriageTexts(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	call := caller(t, c)
	staff := tests.StaffWith(c, "support.tickets.view", "support.tickets.manage")
	client := tests.Client(c)

	postText(c, "+16165550777", "The register is frozen")
	postText(c, "+18005550100", "You've won a cruise")
	waiting := succeeded(t)(call(staff, "support_list_texts", map[string]any{"waiting_only": true}))["waiting"].([]any)
	if len(waiting) != 2 {
		t.Fatalf("waiting %v", waiting)
	}
	jake, spam := idOf(waiting[0]), idOf(waiting[1])

	if _, err := call(staff, "support_assign_text", map[string]any{"text_id": jake, "client_id": client.ID}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("a new contact without a name: %v", err)
	}
	assigned := succeeded(t)(call(staff, "support_assign_text", map[string]any{"text_id": jake, "client_id": client.ID, "name": "Jake"}))
	if assigned["contact"].(map[string]any)["phone"] != "(616) 555-0777" || assigned["text"].(map[string]any)["outcome"] != string(support.Opened) {
		t.Errorf("assigned %v", assigned)
	}

	succeeded(t)(call(staff, "support_dismiss_text", map[string]any{"text_id": spam}))
	c.AssertDatabaseHas("text_messages", db.Values{"id": spam, "outcome": support.Ignored})
	if _, err := call(staff, "support_dismiss_text", map[string]any{"text_id": spam}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("dismissing twice: %v", err)
	}
}

func TestToolsRunAProjectFromStartToBilledMilestone(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	call := caller(t, c)
	staff := tests.StaffWith(c, "projects.projects.view", "projects.projects.manage")
	client := tests.Client(c)
	tests.ContactOf(c, client)

	project := idOf(succeeded(t)(call(staff, "projects_create", map[string]any{"client_id": client.ID, "name": "Office network", "due_on": "2027-02-01"}))["project"])
	milestone := idOf(succeeded(t)(call(staff, "projects_add_milestone", map[string]any{"project_id": project, "name": "Install", "amount": "1500"}))["milestone"])

	internal := succeeded(t)(call(staff, "projects_add_comment", map[string]any{"project_id": project, "body": "Order the switch.", "internal": true}))
	if internal["emailed_client"] != false {
		t.Errorf("internal note %v", internal)
	}
	succeeded(t)(call(staff, "projects_update", map[string]any{"project_id": project, "portal_visible": true, "portal_tasks": false}))
	c.AssertDatabaseHas("projects", db.Values{"id": project, "portal_visible": true, "portal_milestones": true, "portal_tasks": false})
	mail.AssertNothingSent()
	if succeeded(t)(call(staff, "projects_add_comment", map[string]any{"project_id": project, "body": "We start Monday."}))["emailed_client"] != true {
		t.Error("a visible comment should email the client")
	}

	done := succeeded(t)(call(staff, "projects_complete_milestone", map[string]any{"milestone_id": milestone}))
	if done["billed"] != true {
		t.Errorf("completed %v", done)
	}
	c.AssertDatabaseHas("billable_items", db.Values{"client_id": client.ID, "source": "projects"})
	if _, err := call(staff, "projects_complete_milestone", map[string]any{"milestone_id": milestone}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("completing twice: %v", err)
	}

	succeeded(t)(call(staff, "projects_update", map[string]any{"project_id": project, "status": "completed"}))
	got := succeeded(t)(call(staff, "projects_get", map[string]any{"project_id": project}))
	if len(got["comments"].([]any)) != 2 {
		t.Errorf("projects_get comments %v", got["comments"])
	}
	var saved projects.Project
	saved, _ = model.Find[projects.Project](c.Context(), project)
	if saved.Status != projects.Completed {
		t.Errorf("status %s", saved.Status)
	}
}

func TestToolsScheduleAndStopRecurringInvoicesAndWithdrawQuotes(t *testing.T) {
	c := tests.New(t)
	mailtest.New(c)
	call := caller(t, c)
	staff := tests.StaffWith(c, "invoicing.invoices.view", "invoicing.invoices.manage")
	client := tests.Client(c)
	today := date.Today(c.Context())

	if _, err := call(staff, "invoicing_create_recurring", map[string]any{
		"client_id": client.ID, "interval": "weekly", "starts_on": today.String(), "lines": []any{map[string]any{"description": "Care", "quantity": 1, "unit_price": "99"}},
	}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("a weekly plan: %v", err)
	}
	created := succeeded(t)(call(staff, "invoicing_create_recurring", map[string]any{
		"client_id": client.ID, "interval": "monthly", "starts_on": today.AddDays(3).String(),
		"lines": []any{map[string]any{"description": "Website care", "quantity": 1, "unit_price": "99.00"}},
	}))
	plan := idOf(created["recurring"])

	listed := succeeded(t)(call(staff, "invoicing_list_recurring", map[string]any{"client_id": client.ID}))["recurring"].([]any)
	if len(listed) != 1 || !same(listed[0].(map[string]any)["amount"], "99") {
		t.Errorf("listed %v", listed)
	}
	succeeded(t)(call(staff, "invoicing_stop_recurring", map[string]any{"recurring_id": plan}))
	if listed := succeeded(t)(call(staff, "invoicing_list_recurring", nil))["recurring"].([]any); len(listed) != 0 {
		t.Errorf("a stopped plan is still listed: %v", listed)
	}

	quote := sendQuote(t, c, client, today.AddDays(30))
	succeeded(t)(call(staff, "invoicing_withdraw_quote", map[string]any{"quote_id": quote.ID}))
	c.AssertDatabaseHas("quotes", db.Values{"id": quote.ID, "status": invoicing.Withdrawn})
	if _, err := call(staff, "invoicing_withdraw_quote", map[string]any{"quote_id": quote.ID}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("withdrawing twice: %v", err)
	}
}

func TestToolsChangeDraftsAndWithdrawContractsAndProposals(t *testing.T) {
	c := tests.New(t)
	mailtest.New(c)
	call := caller(t, c)
	staff := tests.StaffWith(c, "contracts.contracts.manage", "proposals.proposals.manage")
	client := tests.Client(c)

	draft, err := contracts.CreateDraft(c.Context(), client.ID, "Services agreement", "Draft text.")
	if err != nil {
		t.Fatal(err)
	}
	succeeded(t)(call(staff, "contracts_update", map[string]any{"contract_id": draft.ID, "body": "Final text."}))
	c.AssertDatabaseHas("contracts", db.Values{"id": draft.ID, "title": "Services agreement", "body": "Final text."})

	sent := sentContract(t, c, client)
	if _, err := call(staff, "contracts_update", map[string]any{"contract_id": sent.ID, "body": "Sneaky."}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("changing a sent contract: %v", err)
	}
	succeeded(t)(call(staff, "contracts_withdraw", map[string]any{"contract_id": sent.ID}))
	c.AssertDatabaseHas("contracts", db.Values{"id": sent.ID, "status": contracts.Withdrawn})

	proposal := idOf(succeeded(t)(call(staff, "proposals_draft", map[string]any{
		"client_id": client.ID, "title": "Network refresh", "body": "Scope.",
		"lines": []any{map[string]any{"description": "Switch", "quantity": 1, "unit_price": "400"}},
	}))["proposal"])
	succeeded(t)(call(staff, "proposals_update", map[string]any{
		"proposal_id": proposal, "client_id": client.ID, "title": "Network refresh", "body": "Better scope.",
		"lines": []any{map[string]any{"description": "Switch", "quantity": 2, "unit_price": "400"}},
	}))
	c.AssertDatabaseHas("proposals", db.Values{"id": proposal, "body": "Better scope.", "total": "800.00"})

	if _, err := call(staff, "proposals_withdraw", map[string]any{"proposal_id": proposal}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("withdrawing a draft: %v", err)
	}
	succeeded(t)(call(staff, "proposals_send", map[string]any{"proposal_id": proposal}))
	succeeded(t)(call(staff, "proposals_withdraw", map[string]any{"proposal_id": proposal}))
	c.AssertDatabaseHas("proposals", db.Values{"id": proposal, "status": proposals.Withdrawn})
}

func TestToolsUpdateLeadsAndPartners(t *testing.T) {
	c := tests.New(t)
	call := caller(t, c)
	staff := tests.StaffWith(c, "leads.leads.view", "leads.leads.manage")
	partner := partnerNamed(t, c, "Dana at Lakeshore Insurance")
	lead := leadFor(t, c, "Hudsonville Dental", nil)

	succeeded(t)(call(staff, "leads_update", map[string]any{
		"lead_id": lead.ID, "partner_id": partner.ID, "phone": "616-555-0123", "follow_up_on": "2027-01-15",
	}))
	c.AssertDatabaseHas("leads", db.Values{"id": lead.ID, "partner_id": partner.ID, "source": leads.Referral, "phone": "616-555-0123", "company": "Hudsonville Dental"})

	succeeded(t)(call(staff, "leads_update", map[string]any{"lead_id": lead.ID, "partner_id": 0, "phone": "", "source": "website"}))
	c.AssertDatabaseHas("leads", db.Values{"id": lead.ID, "partner_id": nil, "phone": nil, "source": leads.Website})

	succeeded(t)(call(staff, "leads_update_partner", map[string]any{"partner_id": partner.ID, "kind": "accounting", "email": "dana@cpa.test"}))
	c.AssertDatabaseHas("referral_partners", db.Values{"id": partner.ID, "kind": "accounting", "email": "dana@cpa.test", "name": partner.Name})
	if _, err := call(staff, "leads_update_partner", map[string]any{"partner_id": partner.ID, "kind": "plumbing"}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("an unknown kind: %v", err)
	}
}

func TestToolsStartAndEndAnAgreement(t *testing.T) {
	c := tests.New(t)
	call := caller(t, c)
	plan := essentialsPlan(t, c)
	staff := tests.StaffWith(c, "agreements.agreements.view", "agreements.agreements.manage")
	client := tests.Client(c)

	if _, err := call(staff, "agreements_create", map[string]any{"client_id": client.ID, "starts_on": "2027-02-01"}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("an agreement with no plan or name: %v", err)
	}
	started := succeeded(t)(call(staff, "agreements_create", map[string]any{
		"client_id": client.ID, "plan_id": plan.ID, "quantity": 8, "starts_on": "2027-02-01",
		"add_ons": []any{map[string]any{"description": "1Password", "quantity": 8, "unit_price": "4"}},
	}))
	id := idOf(started["agreement"])
	c.AssertDatabaseHas("agreements", db.Values{"id": id, "name": "Essentials", "pricing": agreements.PerUser, "quantity": 8})
	c.AssertDatabaseHas("agreement_lines", db.Values{"agreement_id": id, "description": "1Password"})

	if _, err := call(staff, "agreements_end", map[string]any{"agreement_id": id, "ends_on": "2027-01-01"}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("ending before the start: %v", err)
	}
	succeeded(t)(call(staff, "agreements_end", map[string]any{"agreement_id": id, "ends_on": "2027-06-30"}))
	c.AssertDatabaseHas("agreements", db.Values{"id": id, "ends_on": "2027-06-30"})
}

func TestToolsRunACheckupThroughToAProposal(t *testing.T) {
	c := tests.New(t)
	call := caller(t, c)
	tech := tests.StaffWith(c, "assessments.assessments.view", "assessments.assessments.manage")
	lead := bookedLead(t, c)

	templates := succeeded(t)(call(tech, "assessments_list_templates", nil))["templates"].([]any)
	if len(templates) == 0 {
		t.Fatal("no checklists")
	}
	started := succeeded(t)(call(tech, "assessments_create", map[string]any{"lead_id": lead.ID}))
	checkup := idOf(started["assessment"])

	if _, err := call(tech, "assessments_answer", map[string]any{"assessment_id": checkup, "key": "mfa_email", "value": "maybe"}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("an answer that isn't yes or no: %v", err)
	}
	answered := succeeded(t)(call(tech, "assessments_answer", map[string]any{"assessment_id": checkup, "key": "mfa_email", "value": "no", "note": "Owner turned it off."}))
	if answered["answer"].(map[string]any)["risk"] != string(assessments.Critical) {
		t.Errorf("answer %v", answered)
	}

	if _, err := call(tech, "assessments_share", map[string]any{"assessment_id": checkup}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("sharing an unfinished checkup: %v", err)
	}
	succeeded(t)(call(tech, "assessments_complete", map[string]any{"assessment_id": checkup, "summary": "Turn on MFA first."}))
	moved, _ := model.Find[leads.Lead](c.Context(), lead.ID)
	if moved.Stage != leads.CheckupDone {
		t.Errorf("lead stage %s", moved.Stage)
	}

	if _, err := call(tech, "assessments_draft_proposal", map[string]any{"assessment_id": checkup, "title": "Fix the risks"}); tools.KindOf(err) != tools.KindDenied {
		t.Errorf("a proposal without proposals permission: %v", err)
	}
	writer := tests.StaffWith(c, "assessments.assessments.manage", "proposals.proposals.manage")
	drafted := succeeded(t)(call(writer, "assessments_draft_proposal", map[string]any{"assessment_id": checkup, "title": "Fix the risks"}))
	if drafted["proposal"].(map[string]any)["status"] != string(proposals.Draft) {
		t.Errorf("drafted %v", drafted)
	}

	succeeded(t)(call(tech, "assessments_share", map[string]any{"assessment_id": checkup}))
	shared, _ := model.Find[assessments.Assessment](c.Context(), checkup)
	if shared.SharedAt == nil || shared.ClientID == nil {
		t.Errorf("shared %+v", shared)
	}
}

func TestToolsListLoggedTime(t *testing.T) {
	c := tests.New(t)
	call := caller(t, c)
	staff := tests.StaffWith(c, "timesheets.time.log")
	client := tests.Client(c)

	today := date.Today(c.Context())
	succeeded(t)(call(staff, "timesheets_log_time", map[string]any{"client_id": client.ID, "hours": "1.5", "description": "Printer", "worked_on": today.AddDays(-10).String()}))
	succeeded(t)(call(staff, "timesheets_log_time", map[string]any{"client_id": client.ID, "hours": "2", "description": "Switch", "worked_on": today.AddDays(-2).String()}))

	listed := succeeded(t)(call(staff, "timesheets_list_time", map[string]any{"client_id": client.ID, "from": today.AddDays(-5).String()}))
	if entries := listed["entries"].([]any); len(entries) != 1 || !same(listed["total_hours"], "2") {
		t.Errorf("listed %v", listed)
	}
	if mine := succeeded(t)(call(staff, "timesheets_list_time", map[string]any{"mine": true})); len(mine["entries"].([]any)) != 2 {
		t.Errorf("mine %v", mine)
	}
}
