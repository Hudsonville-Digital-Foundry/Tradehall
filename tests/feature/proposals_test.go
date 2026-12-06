package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/automations"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
	"tradehall/modules/proposals"
	"tradehall/tests"
)

// proposalWithContract sends a priced proposal with a draft contract through the staff form.
func proposalWithContract(t *testing.T, c *laraveltest.Client, client *models.Client, expiresOn date.Date) (proposals.Proposal, contracts.Contract) {
	t.Helper()

	contract, err := contracts.CreateDraft(c.Context(), client.ID, "Managed IT agreement", "## Terms\n\nMonthly support.")
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(tests.Owner(c)).PostJSON("/proposals", map[string]any{
		"client_id":   client.ID,
		"title":       "Office network refresh",
		"body":        "## Scope\n\nNew switches and access points.",
		"expires_on":  expiresOn.String(),
		"due_days":    14,
		"contract_id": contract.ID,
		"lines":       []map[string]string{{"description": "Access point install", "quantity": "4", "unit_price": "250.00"}},
		"send":        true,
	}).AssertRedirectContains("/proposals/")

	proposal, err := model.Query[proposals.Proposal]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return proposal, contract
}

func TestSendingAProposalSendsItsQuoteAndContractWithIt(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	client := tests.Client(c)
	tests.ContactOf(c, client)

	c.ActingAs(tests.StaffWith(c, "proposals.proposals.view")).PostJSON("/proposals", map[string]any{"client_id": client.ID}).AssertForbidden()
	other, err := contracts.CreateDraft(c.Context(), tests.Client(c).ID, "Someone else's", "Terms")
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(tests.Owner(c)).From("/proposals/create").PostJSON("/proposals", map[string]any{
		"client_id": client.ID, "title": "Refresh", "body": "Scope", "expires_on": "2099-01-01", "due_days": 14, "contract_id": other.ID,
	}).AssertRedirect("/proposals/create")
	c.AssertDatabaseCount("proposals", 0)

	proposal, contract := proposalWithContract(t, c, client, date.Today(c.Context()).AddDays(20))

	if proposal.Status != proposals.Sent || proposal.QuoteID == nil || !proposal.Total.Equal(numeric.MustParse("1000.00")) {
		t.Fatalf("the proposal wasn't sent with its pricing: %+v", proposal)
	}
	c.AssertDatabaseHas("quotes", db.Values{
		"id": *proposal.QuoteID, "status": invoicing.Sent, "total": "1000.00", "answer_url": fmt.Sprintf("/portal/proposals/%d", proposal.ID),
	})
	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "status": contracts.Sent})
	mails.AssertQueued[proposals.SentMail](func(m proposals.SentMail, _ mail.QueuedEmail) bool {
		return m.Number == "P-00001" && m.Priced && m.Contract && m.Total == "1000.00"
	})
	// The proposal's email carries the quote and the contract.
	mails.AssertQueuedTimes[invoicing.QuoteMail](0)
	mails.AssertQueuedTimes[contracts.SentMail](0)
}

func TestAcceptingAProposalSignsTheContractAndIssuesTheInvoice(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	proposal, contract := proposalWithContract(t, c, client, date.Today(c.Context()).AddDays(20))
	automation := automationOn(t, c, "proposals.proposal_accepted", `export default function (event, tradehall) {
  tradehall.log("accepted", event.proposal.number, event.contract.signer_name, event.invoice.number);
}`, nil)
	acceptPath := fmt.Sprintf("/portal/proposals/%d/accept", proposal.ID)

	// The quote is answered through the proposal, never on its own.
	c.ActingAs(contact).Post(fmt.Sprintf("/portal/quotes/%d/accept", *proposal.QuoteID), nil).
		AssertRedirect(fmt.Sprintf("/portal/proposals/%d", proposal.ID))
	c.AssertDatabaseHas("quotes", db.Values{"id": *proposal.QuoteID, "status": invoicing.Sent})

	tests.Page(c.ActingAs(contact).Get(fmt.Sprintf("/portal/proposals/%d", proposal.ID)).AssertOK(), "Proposals/Portal/Show")
	c.ActingAs(contact).PostJSON(acceptPath, map[string]any{"name": "Dana Whitfield"}).AssertUnprocessable()
	c.ActingAs(contact).PostJSON(acceptPath, map[string]any{"name": "Dana Whitfield", "agree": true}).AssertRedirectContains("/portal/invoices/")

	accepted, err := model.Find[proposals.Proposal](c.Context(), proposal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if accepted.Status != proposals.Accepted || accepted.InvoiceID == nil || *accepted.AcceptedName != "Dana Whitfield" || *accepted.AnsweredBy != contact.ID {
		t.Fatalf("the acceptance wasn't recorded: %+v", accepted)
	}
	signed := findContract(t, c, contract.ID)
	if signed.Status != contracts.Signed || *signed.SignerName != "Dana Whitfield" || !signed.Intact() {
		t.Errorf("the contract wasn't signed: %+v", signed)
	}
	c.AssertDatabaseHas("quotes", db.Values{"id": *proposal.QuoteID, "status": invoicing.Accepted, "invoice_id": *accepted.InvoiceID})
	c.AssertDatabaseHas("invoices", db.Values{"id": *accepted.InvoiceID, "client_id": client.ID, "total": "1000.00", "due_on": date.Today(c.Context()).AddDays(14)})

	runs := runsOf(t, c, automation)
	if len(runs) != 1 || runs[0].Status != automations.Succeeded {
		t.Fatalf("the automation didn't run on proposals.proposal_accepted: %+v", runs)
	}
	if logs := strings.Join(runs[0].Logs.V, "\n"); !strings.Contains(logs, "accepted P-00001 Dana Whitfield INV-") {
		t.Errorf("the event is missing the contract or invoice: %s", logs)
	}

	// A proposal is answered once.
	c.ActingAs(contact).PostJSON(acceptPath, map[string]any{"name": "Dana Whitfield", "agree": true})
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/decline", proposal.ID), map[string]any{})
	c.AssertDatabaseHas("proposals", db.Values{"id": proposal.ID, "status": proposals.Accepted})
	c.AssertDatabaseCount("invoices", 1)
}

func TestDecliningAProposalDeclinesItsQuoteAndContract(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	proposal, contract := proposalWithContract(t, c, client, date.Today(c.Context()).AddDays(20))

	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/decline", proposal.ID), map[string]any{"reason": "Over budget this quarter."})

	c.AssertDatabaseHas("proposals", db.Values{"id": proposal.ID, "status": proposals.Declined, "decline_reason": "Over budget this quarter."})
	c.AssertDatabaseHas("quotes", db.Values{"id": *proposal.QuoteID, "status": invoicing.Declined})
	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "status": contracts.Declined})
	c.AssertDatabaseCount("invoices", 0)
}

func TestWithdrawnExpiredAndOtherClientsProposalsCannotBeAccepted(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	withdrawn, contract := proposalWithContract(t, c, client, date.Today(c.Context()).AddDays(20))
	theirs, _ := proposalWithContract(t, c, tests.Client(c), date.Today(c.Context()).AddDays(20))

	expired, _ := proposalWithContract(t, c, client, date.Today(c.Context()).AddDays(20))
	if err := model.Update(c.Context(), &expired, db.Values{"expires_on": date.Today(c.Context()).AddDays(-1)}); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(tests.StaffWith(c, "proposals.proposals.view")).Post(fmt.Sprintf("/proposals/%d/withdraw", withdrawn.ID), nil).AssertForbidden()
	c.ActingAs(tests.Owner(c)).Post(fmt.Sprintf("/proposals/%d/withdraw", withdrawn.ID), nil)
	c.AssertDatabaseHas("quotes", db.Values{"id": *withdrawn.QuoteID, "status": invoicing.Withdrawn})
	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "status": contracts.Withdrawn})

	sign := map[string]any{"name": "Dana Whitfield", "agree": true}
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/accept", withdrawn.ID), sign).AssertNotFound()
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/accept", theirs.ID), sign).AssertNotFound()
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/proposals/%d", theirs.ID)).AssertNotFound()
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/accept", expired.ID), sign)

	c.AssertDatabaseHas("proposals", db.Values{"id": expired.ID, "status": proposals.Sent})
	c.AssertDatabaseCount("invoices", 0)
	c.ActingAs(contact).Get("/proposals").AssertForbidden()
}

func TestAProposalWithoutPricingOrContractIsSimplyAccepted(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)

	c.ActingAs(tests.Owner(c)).PostJSON("/proposals", map[string]any{
		"client_id": client.ID, "title": "Phone system plan", "body": "We'll move you to cloud phones.",
		"expires_on": date.Today(c.Context()).AddDays(5).String(), "due_days": 30,
	}).AssertRedirectContains("/proposals/")
	proposal, err := model.Query[proposals.Proposal]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("proposals", db.Values{"id": proposal.ID, "status": proposals.Draft})
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/proposals/%d", proposal.ID)).AssertNotFound()

	c.ActingAs(tests.Owner(c)).Post(fmt.Sprintf("/proposals/%d/send", proposal.ID), nil)
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/proposals/%d/accept", proposal.ID), map[string]any{"name": "Dana Whitfield", "agree": true}).
		AssertRedirect(fmt.Sprintf("/portal/proposals/%d", proposal.ID))

	c.AssertDatabaseHas("proposals", db.Values{"id": proposal.ID, "status": proposals.Accepted, "quote_id": nil, "invoice_id": nil})
	c.AssertDatabaseCount("quotes", 0)
}
