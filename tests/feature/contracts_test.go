package feature_test

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/contracts"
	"tradehall/tests"
)

const agreement = "## Services\n\nWe look after your network.\n\n<script>alert(1)</script>\n\n[Pay](javascript:alert(1))"

func sentContract(t *testing.T, c *laraveltest.Client, client *models.Client) contracts.Contract {
	t.Helper()

	contract, err := contracts.CreateDraft(c.Context(), client.ID, "Managed IT agreement", agreement)
	if err != nil {
		t.Fatal(err)
	}
	if err := contracts.Send(c.Context(), &contract, tests.Owner(c), true); err != nil {
		t.Fatal(err)
	}

	return contract
}

func findContract(t *testing.T, c *laraveltest.Client, id int64) contracts.Contract {
	t.Helper()

	contract, err := model.Find[contracts.Contract](c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return contract
}

func TestStaffDraftEditAndSendContracts(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	client := tests.Client(c)
	tests.ContactOf(c, client)
	owner := tests.Owner(c)

	c.ActingAs(tests.StaffWith(c, "contracts.contracts.view")).
		PostJSON("/contracts", map[string]any{"client_id": client.ID, "title": "MSA", "body": "Terms"}).AssertForbidden()
	c.ActingAs(owner).PostJSON("/contracts", map[string]any{"client_id": client.ID}).AssertUnprocessable()

	c.ActingAs(owner).PostJSON("/contracts", map[string]any{"client_id": client.ID, "title": "MSA", "body": "Draft terms"}).
		AssertRedirectContains("/contracts/")
	c.AssertDatabaseHas("contracts", db.Values{"client_id": client.ID, "number": "C-00001", "status": contracts.Draft})
	mails.AssertQueuedTimes[contracts.SentMail](0)

	contract, err := model.Query[contracts.Contract]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(owner).PutJSON(fmt.Sprintf("/contracts/%d", contract.ID), map[string]any{
		"client_id": client.ID, "title": "Managed services agreement", "body": "Final terms", "send": true,
	}).AssertRedirect(fmt.Sprintf("/contracts/%d", contract.ID))

	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "title": "Managed services agreement", "body": "Final terms", "status": contracts.Sent, "sent_by": owner.ID})
	mails.AssertQueued[contracts.SentMail](func(m contracts.SentMail, _ mail.QueuedEmail) bool {
		return m.Number == "C-00001" && strings.HasSuffix(m.URL, fmt.Sprintf("/portal/contracts/%d", contract.ID))
	})

	// The text is locked once sent.
	c.ActingAs(owner).PutJSON(fmt.Sprintf("/contracts/%d", contract.ID), map[string]any{
		"client_id": client.ID, "title": "Changed", "body": "Changed",
	}).AssertStatus(409)
	c.ActingAs(owner).Delete(fmt.Sprintf("/contracts/%d", contract.ID)).AssertStatus(409)
	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "body": "Final terms"})
}

func TestAClientSignsAContractWithTheirTypedName(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	contract := sentContract(t, c, client)
	signPath := fmt.Sprintf("/portal/contracts/%d/sign", contract.ID)

	tests.Page(c.ActingAs(contact).Get(fmt.Sprintf("/portal/contracts/%d", contract.ID)).AssertOK(), "Contracts/Portal/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("body_html", func(html string) bool {
				return strings.Contains(html, "<h2>Services</h2>") && !strings.Contains(html, "<script") && !strings.Contains(html, "javascript:")
			})
		})
	if findContract(t, c, contract.ID).ViewedAt == nil {
		t.Error("opening the contract wasn't recorded")
	}

	// Signing needs a name and consent to sign electronically.
	c.ActingAs(contact).PostJSON(signPath, map[string]any{"name": "Dana Whitfield"}).AssertUnprocessable()
	c.ActingAs(contact).PostJSON(signPath, map[string]any{"name": "", "agree": true}).AssertUnprocessable()

	c.ActingAs(contact).WithHeader("User-Agent", "TestBrowser/1.0").
		PostJSON(signPath, map[string]any{"name": "  Dana   Whitfield ", "agree": true}).
		AssertRedirect(fmt.Sprintf("/portal/contracts/%d", contract.ID))

	signed := findContract(t, c, contract.ID)
	if signed.Status != contracts.Signed || signed.SignedAt == nil || *signed.SignerName != "Dana Whitfield" ||
		*signed.SignerID != contact.ID || *signed.SignerEmail != contact.Email || *signed.SignerUserAgent != "TestBrowser/1.0" ||
		signed.SignerIP == nil || *signed.SignerIP == "" {
		t.Fatalf("the signature wasn't recorded: %+v", signed)
	}
	if !signed.Intact() || len(*signed.DocumentHash) != 64 {
		t.Errorf("the document fingerprint is wrong: %v", *signed.DocumentHash)
	}
	mails.AssertQueued[contracts.SignedMail](func(m contracts.SignedMail, _ mail.QueuedEmail) bool {
		return m.Signer == "Dana Whitfield" && strings.HasSuffix(m.URL, fmt.Sprintf("/contracts/%d/print", contract.ID))
	})
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "module": "contracts", "description": "Contract C-00001 signed by Dana Whitfield"})

	// The signing record prints for the client and for staff.
	record := c.ActingAs(contact).Get(fmt.Sprintf("/contracts/%d/print", contract.ID)).AssertOK().Body
	for _, want := range []string{"Dana Whitfield", *signed.DocumentHash, "TestBrowser/1.0", "matches the text that was signed"} {
		if !strings.Contains(record, want) {
			t.Errorf("the printable record is missing %q", want)
		}
	}
	c.ActingAs(tests.Owner(c)).Get(fmt.Sprintf("/contracts/%d/print", contract.ID)).AssertOK()

	// A contract is signed once.
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/contracts/%d/decline", contract.ID), map[string]any{})
	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "status": contracts.Signed})
}

func TestAClientDeclinesAContract(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	contract := sentContract(t, c, client)

	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/contracts/%d/decline", contract.ID), map[string]any{"reason": "We need a 60-day notice period."})

	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "status": contracts.Declined, "decline_reason": "We need a 60-day notice period."})
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/contracts/%d/sign", contract.ID), map[string]any{"name": "Dana", "agree": true})
	c.AssertDatabaseHas("contracts", db.Values{"id": contract.ID, "status": contracts.Declined})
}

func TestContactsSeeOnlyTheirOwnSentContracts(t *testing.T) {
	c := tests.New(t)
	mine := tests.Client(c)
	contact := tests.ContactOf(c, mine)
	theirs := sentContract(t, c, tests.Client(c))
	draft, err := contracts.CreateDraft(c.Context(), mine.ID, "Not ready", "Draft")
	if err != nil {
		t.Fatal(err)
	}
	withdrawn := sentContract(t, c, mine)
	c.ActingAs(tests.Owner(c)).Post(fmt.Sprintf("/contracts/%d/withdraw", withdrawn.ID), nil)

	for _, id := range []int64{theirs.ID, draft.ID, withdrawn.ID} {
		c.ActingAs(contact).Get(fmt.Sprintf("/portal/contracts/%d", id)).AssertNotFound()
		c.ActingAs(contact).Get(fmt.Sprintf("/contracts/%d/print", id)).AssertNotFound()
		c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/contracts/%d/sign", id), map[string]any{"name": "Dana", "agree": true}).AssertNotFound()
	}
	c.ActingAs(contact).Get("/contracts").AssertForbidden()
	tests.Page(c.ActingAs(contact).Get("/portal/contracts").AssertOK(), "Contracts/Portal/Index").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("contracts", 0) })
}

func TestContractTemplatesFillInTheClient(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	owner := tests.Owner(c)

	c.ActingAs(tests.StaffWith(c, "contracts.contracts.view")).Get("/contract-templates").AssertForbidden()
	c.ActingAs(owner).PostJSON("/contract-templates", map[string]any{
		"name": "Managed services", "body": "This agreement between {business} and {client} starts {date}.",
	}).AssertRedirect("/contract-templates")
	template, err := model.Query[contracts.Template]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	tool := toolNamed(t, contracts.New().Tools(), "contracts_draft_contract")
	result, err := tool.Run(c.Context(), tools.Invocation{
		User:      owner,
		Arguments: jsontext.Value(fmt.Sprintf(`{"client_id": %d, "title": "MSA", "template_id": %d}`, client.ID, template.ID)),
	})
	if err != nil {
		t.Fatal(err)
	}
	drafted := result.(map[string]any)["contract"].(contracts.Contract)
	if drafted.Status != contracts.Draft || !strings.Contains(drafted.Body, "between Tradehall and "+client.Name+" starts ") || strings.Contains(drafted.Body, "{date}") {
		t.Errorf("the template wasn't filled in: %q", drafted.Body)
	}

	c.ActingAs(owner).Delete(fmt.Sprintf("/contract-templates/%d", template.ID)).AssertRedirect("/contract-templates")
	c.AssertDatabaseCount("contract_templates", 0)
	c.AssertDatabaseHas("contracts", db.Values{"id": drafted.ID})
}

func toolNamed(t *testing.T, all []tools.Tool, name string) tools.Tool {
	t.Helper()

	for _, tool := range all {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("no tool %s", name)

	return tools.Tool{}
}
