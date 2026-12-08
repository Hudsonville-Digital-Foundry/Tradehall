package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/modules/agreements"
	"tradehall/modules/assessments"
	"tradehall/modules/leads"
	"tradehall/modules/proposals"
	"tradehall/tests"
)

func finish(t *testing.T, c *laraveltest.Client, assessment assessments.Assessment, summary string) {
	t.Helper()
	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/checkups/%d/completion", assessment.ID), map[string]any{"summary": summary}).
		AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))
}

func clientCheckup(t *testing.T, c *laraveltest.Client, client *models.Client) assessments.Assessment {
	t.Helper()
	c.ActingAs(tests.Owner(c)).PostJSON("/checkups", map[string]any{
		"template_id": techCheckup(t, c).ID, "client_id": client.ID, "performed_on": "2027-01-12",
	}).AssertRedirectContains("/checkups/")
	assessment, err := model.Query[assessments.Assessment]().WhereEq("client_id", client.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return assessment
}

func TestTheReportShowsFindingsAndInsuranceReadinessWithoutNotes(t *testing.T) {
	c := tests.New(t)
	assessment := startCheckup(t, c, bookedLead(t, c))
	answer(c, assessment, "mfa_email", map[string]any{"value": "no", "note": "Owner turned it off, don't quote this."})
	answer(c, assessment, "restore_tested", map[string]any{"value": "yes"})
	answer(c, assessment, "training", map[string]any{"value": "na"})
	finish(t, c, assessment, "Turn on MFA first.")

	res := tests.Page(c.ActingAs(tests.StaffWith(c, "assessments.assessments.view")).Get(fmt.Sprintf("/checkups/%d/report", assessment.ID)), "Assessments/Report")
	report := res.Prop[map[string]any]("report")
	findings := report["findings"].([]any)
	if len(findings) != 1 || findings[0].(map[string]any)["risk"] != "critical" {
		t.Fatalf("findings %v", findings)
	}
	statuses := map[string]string{}
	for _, item := range report["insurance"].([]any) {
		row := item.(map[string]any)
		statuses[row["item_key"].(string)] = row["status"].(string)
	}
	if statuses["mfa_email"] != "gap" || statuses["restore_tested"] != "ready" || statuses["training"] != "not_needed" || statuses["edr"] != "unverified" {
		t.Errorf("insurance statuses %v", statuses)
	}
	if report["insurance_ready"] != float64(1) || report["insurance_total"].(float64) != float64(len(statuses)-1) {
		t.Errorf("ready %v of %v", report["insurance_ready"], report["insurance_total"])
	}
	if body := res.Body; strings.Contains(body, "quote this") || strings.Contains(body, "port forwards") {
		t.Error("a tech note or tip reached the report")
	}
}

func TestSharingPutsTheReportInTheClientsPortal(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	other := tests.ContactOf(c, tests.Client(c))
	assessment := clientCheckup(t, c, client)
	share := fmt.Sprintf("/checkups/%d/sharing", assessment.ID)
	portal := fmt.Sprintf("/portal/checkups/%d", assessment.ID)

	c.ActingAs(tests.Owner(c)).From(fmt.Sprintf("/checkups/%d", assessment.ID)).Post(share, nil).AssertRedirectBackWithErrors("sharing")
	finish(t, c, assessment, "All good.")
	c.ActingAs(contact).Get(portal).AssertNotFound()
	tests.Page(c.ActingAs(contact).Get("/portal/checkups"), "Assessments/Portal/Index")

	c.ActingAs(tests.StaffWith(c, "assessments.assessments.view")).Post(share, nil).AssertForbidden()
	c.ActingAs(tests.Owner(c)).Post(share, nil).AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))

	list := tests.Page(c.ActingAs(contact).Get("/portal/checkups"), "Assessments/Portal/Index").Prop[[]any]("checkups")
	if len(list) != 1 {
		t.Fatalf("portal lists %d checkups", len(list))
	}
	tests.Page(c.ActingAs(contact).Get(portal), "Assessments/Portal/Show")
	tests.Page(c.ActingAs(contact).Get(portal+"/print"), "Assessments/Report")
	c.ActingAs(other).Get(portal).AssertNotFound()
	c.ActingAs(contact).Get(fmt.Sprintf("/checkups/%d/report", assessment.ID)).AssertForbidden()

	c.ActingAs(tests.Owner(c)).Delete(share).AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))
	c.ActingAs(contact).Get(portal).AssertNotFound()

	// A lead has no portal to share with.
	lead := startCheckup(t, c, bookedLead(t, c))
	finish(t, c, lead, "")
	c.ActingAs(tests.Owner(c)).From(fmt.Sprintf("/checkups/%d", lead.ID)).Post(fmt.Sprintf("/checkups/%d/sharing", lead.ID), nil).
		AssertRedirectBackWithErrors("sharing")
}

func TestAProposalFromACheckupWinsTheLeadAndStartsItsPlan(t *testing.T) {
	c := tests.New(t)
	plan := essentialsPlan(t, c)
	lead := bookedLead(t, c)
	assessment := startCheckup(t, c, lead)
	answer(c, assessment, "people", map[string]any{"value": "8"})
	answer(c, assessment, "mfa_email", map[string]any{"value": "no"})
	answer(c, assessment, "edr", map[string]any{"value": "unsure"})
	createPath := fmt.Sprintf("/checkups/%d/proposal/create", assessment.ID)
	storePath := fmt.Sprintf("/checkups/%d/proposal", assessment.ID)

	c.ActingAs(tests.Owner(c)).Get(createPath).AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))
	finish(t, c, assessment, "Good bones, but no MFA on email.")

	c.ActingAs(tests.StaffWith(c, "assessments.assessments.view", "assessments.assessments.manage")).Get(createPath).AssertForbidden()
	res := tests.Page(c.ActingAs(tests.Owner(c)).Get(createPath), "Assessments/Proposal")
	if quantities := res.Prop[map[string]any]("quantities"); quantities["per_user"] != float64(8) {
		t.Errorf("quantities %v", quantities)
	}

	c.ActingAs(tests.Owner(c)).PostJSON(storePath, map[string]any{
		"title": "IT support for Lakeshore Insurance Agency", "plan_id": plan.ID, "quantity": 8, "expires_on": "2099-01-01",
		"lines": []map[string]any{{"description": "Onboarding", "quantity": "1", "unit_price": "750"}},
	}).AssertRedirectContains("/proposals/")

	linked, _ := model.Find[leads.Lead](c.Context(), lead.ID)
	if linked.ClientID == nil || linked.Stage != leads.CheckupDone {
		t.Fatalf("lead %+v", linked)
	}
	drafted, _ := model.Find[assessments.Assessment](c.Context(), assessment.ID)
	if drafted.ProposalID == nil || drafted.ClientID == nil || *drafted.ClientID != *linked.ClientID || *drafted.PlanQuantity != 8 {
		t.Fatalf("assessment %+v", drafted)
	}
	proposal, _ := model.Find[proposals.Proposal](c.Context(), *drafted.ProposalID)
	for _, want := range []string{"### Fix now", "Good bones", "## Cyber insurance readiness", "## Ongoing support: Essentials", "$65 a user a month for 8 users: $520 a month"} {
		if !strings.Contains(proposal.Body, want) {
			t.Errorf("the proposal doesn't say %q:\n%s", want, proposal.Body)
		}
	}
	if !same(proposal.Total, "750") {
		t.Errorf("total = %v", proposal.Total)
	}

	c.ActingAs(tests.Owner(c)).Post(fmt.Sprintf("/proposals/%d/send", proposal.ID), nil)
	if sent, _ := model.Find[leads.Lead](c.Context(), lead.ID); sent.Stage != leads.ProposalSent {
		t.Fatalf("after sending, the lead is %s", sent.Stage)
	}

	client, _ := model.Find[models.Client](c.Context(), *linked.ClientID)
	contact := tests.ContactOf(c, &client)
	clients, _ := model.Query[models.Client]().Count(c.Context())
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/accept", proposal.ID), map[string]any{"name": contact.Name, "agree": true}).
		AssertRedirectContains("/portal/invoices/")

	won, _ := model.Find[leads.Lead](c.Context(), lead.ID)
	if won.Stage != leads.Won || *won.ClientID != client.ID {
		t.Errorf("after accepting, the lead is %+v", won)
	}
	if after, _ := model.Query[models.Client]().Count(c.Context()); after != clients {
		t.Errorf("winning the lead made another client: %d, then %d", clients, after)
	}
	agreement, err := model.Query[agreements.Agreement]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatalf("no agreement started: %v", err)
	}
	if agreement.Name != "Essentials" || agreement.Quantity != 8 || *agreement.PlanID != plan.ID {
		t.Errorf("agreement %+v", agreement)
	}
	c.AssertDatabaseHas("assessments", db.Values{"id": assessment.ID, "client_id": client.ID})
}
