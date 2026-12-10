package feature_test

import (
	"testing"

	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/invoicing"
	"tradehall/tests"
)

func TestImportingAPastInvoiceKeepsItsRecordAndEmailsNobody(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	client := tests.Client(c)
	email := "billing@example.com"
	if err := model.Create(c.Context(), &models.ClientContact{ClientID: client.ID, Name: "Billing", Email: &email, IsBilling: true}); err != nil {
		t.Fatal(err)
	}
	token := personalToken(t, c, tests.Owner(c))
	arguments := map[string]any{
		"client_id": client.ID, "number": "0058", "status": "paid",
		"issued_on": "2024-12-28", "due_on": "2024-12-29", "closed_on": "2024-12-29",
		"lines": []map[string]any{{"description": "Hosting", "quantity": 1, "unit_price": "149.82"}},
	}
	call := rpc("tools/call", map[string]any{"name": "invoicing_import_invoice", "arguments": arguments})

	c.WithToken(token).PostJSON("/mcp", call).AssertOK().AssertJSONPath("result.isError", false)

	invoice, err := model.Query[invoicing.Invoice]().WhereEq("number", "0058").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !invoice.IsPaid() || invoice.IssuedOn.String() != "2024-12-28" || !invoice.Total.Equal(numeric.MustParse("149.82")) {
		t.Errorf("imported %+v", invoice)
	}
	if invoice.PaidAt == nil || invoice.PaidAt.UTC().Format("2006-01-02") != "2024-12-29" {
		t.Errorf("paid at %v", invoice.PaidAt)
	}
	mails.AssertQueuedTimes[invoicing.IssuedMail](0)
	mails.AssertQueuedTimes[invoicing.ReceiptMail](0)
	mails.AssertNothingSent()
	c.AssertDatabaseCount("activities", 0)

	c.WithToken(token).PostJSON("/mcp", call).AssertOK().AssertJSONPath("result.isError", true)
	c.AssertDatabaseCount("invoices", 1)

	if next := issue(t, c, client); next.Number != "INV-00002" {
		t.Errorf("the next invoice is %s", next.Number)
	}
	mails.AssertQueuedTimes[invoicing.IssuedMail](1)
}

func TestAnImportedInvoiceCannotTakeATradehallNumberOrAFutureDate(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	token := personalToken(t, c, tests.Owner(c))

	for _, change := range []map[string]any{
		{"number": "inv-00009"}, {"issued_on": "2999-01-01", "due_on": "2999-01-02"}, {"status": "lost"}, {"due_on": "2024-01-01"},
	} {
		arguments := map[string]any{
			"client_id": client.ID, "number": "0058", "status": "paid", "issued_on": "2024-12-28", "due_on": "2024-12-29",
			"lines": []map[string]any{{"description": "Hosting", "quantity": 1, "unit_price": 20}},
		}
		for key, value := range change {
			arguments[key] = value
		}
		c.WithToken(token).PostJSON("/mcp", rpc("tools/call", map[string]any{
			"name": "invoicing_import_invoice", "arguments": arguments,
		})).AssertOK().AssertJSONPath("result.isError", true)
	}
	c.AssertDatabaseCount("invoices", 0)
}
