package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/webtest"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/tools"
	"tradehall/modules/invoicing"
	"tradehall/tests"
)

func TestAPartialCheckLeavesTheRestDueAndTheLastPaymentPaysTheInvoice(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	invoice := issue(t, c, client)
	path := fmt.Sprintf("/invoices/%d/payments", invoice.ID)

	c.ActingAs(owner).PostJSON(path, map[string]any{
		"amount": "100.00", "method": "check", "reference": "1047", "paid_on": "2026-12-01", "memo": "Mailed with a note",
	}).AssertRedirectContains("/invoices/")

	partly, err := model.Find[invoicing.Invoice](c.Context(), invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if partly.Status != invoicing.Open || !partly.AmountPaid.Equal(numeric.MustParse("100.00")) || !partly.Balance().Equal(numeric.MustParse("90.00")) {
		t.Fatalf("after a partial payment the invoice is %q with %s paid and %s due, want open, 100.00 and 90.00", partly.Status, partly.AmountPaid, partly.Balance())
	}
	c.AssertDatabaseHas("invoice_payments", db.Values{
		"invoice_id": invoice.ID, "method": "check", "reference": "1047", "memo": "Mailed with a note", "recorded_by_id": owner.ID,
	})
	c.AssertDatabaseHas("activities", db.Values{
		"client_id": client.ID, "module": "invoicing", "description": "Check #1047 for $100.00 received for " + invoice.Number + ", $90.00 still due",
	})

	c.ActingAs(owner).PostJSON(path, map[string]any{"method": "cash"}).AssertRedirectContains("/invoices/")

	paid, err := model.Find[invoicing.Invoice](c.Context(), invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !paid.IsPaid() || paid.PaidAt == nil || !paid.Balance().IsZero() {
		t.Errorf("after the rest is paid the invoice is %q with %s due, want paid with nothing due", paid.Status, paid.Balance())
	}
	c.AssertDatabaseCount("invoice_payments", 2)
	cash, err := model.Query[invoicing.Payment]().WhereEq("invoice_id", invoice.ID).WhereEq("method", invoicing.Cash).First(c.Context())
	if err != nil || !cash.Amount.Equal(numeric.MustParse("90.00")) {
		t.Errorf("the cash payment is %+v (%v), want the 90.00 balance", cash, err)
	}
}

func TestAPaymentCantBeMoreThanTheBalanceOrInTheFuture(t *testing.T) {
	c := tests.New(t)
	invoice := issue(t, c, tests.Client(c))
	path := fmt.Sprintf("/invoices/%d/payments", invoice.ID)
	owner := tests.Owner(c)

	c.ActingAs(owner).PostJSON(path, map[string]any{"amount": "190.01", "method": "check"}).AssertInvalid("amount")
	c.ActingAs(owner).PostJSON(path, map[string]any{"method": "check", "paid_on": "2999-01-01"}).AssertInvalid("paid_on")
	c.ActingAs(owner).PostJSON(path, map[string]any{"amount": "0", "method": "check"}).AssertInvalid("amount")
	c.ActingAs(owner).PostJSON(path, map[string]any{"method": "online"}).AssertInvalid("method")
	c.ActingAs(tests.StaffWith(c, "invoicing.invoices.view")).PostJSON(path, map[string]any{"method": "check"}).AssertForbidden()

	c.AssertDatabaseCount("invoice_payments", 0)
}

func TestClientsSeeTheirPaymentsButNotTheMemo(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	invoice := issue(t, c, client)
	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/invoices/%d/payments", invoice.ID), map[string]any{
		"amount": "50.00", "method": "check", "reference": "2210", "memo": "Staff eyes only",
	})

	tests.Page(c.ActingAs(tests.Owner(c)).Get(fmt.Sprintf("/invoices/%d", invoice.ID)), "Invoicing/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("balance", "140.00").
				First("payments", func(payment *webtest.JSON) { payment.Equals("memo", "Staff eyes only").Etc() })
		})
	tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get(fmt.Sprintf("/portal/invoices/%d", invoice.ID)), "Invoicing/Portal/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("balance", "140.00").
				First("payments", func(payment *webtest.JSON) {
					payment.Equals("reference", "2210").Equals("method", "check").Missing("memo").Missing("recorded_by").Etc()
				})
		})
}

func TestPaymentsPublishAnAutomationEvent(t *testing.T) {
	c := tests.New(t)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	invoice := issue(t, c, tests.Client(c))

	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/invoices/%d/payments", invoice.ID), map[string]any{"amount": "40.00", "method": "bank_transfer"})

	events.AssertDispatched(func(e catalog.Event) bool {
		payment, ok := e.Data["payment"].(invoicing.Payment)
		return e.Key == "invoicing.payment_recorded" && ok && payment.Method == invoicing.BankTransfer
	})
	events.AssertNotDispatched(func(e catalog.Event) bool { return e.Key == "invoicing.invoice_paid" })
}

func TestAgentsRecordPartialPaymentsWithACheckNumber(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	invoice := issue(t, c, tests.Client(c))
	registry := core.RegistryFrom(c.Context())
	call := func(input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(c.Context(), owner, "invoicing_record_payment", tools.Invocation{Arguments: jsontext.Value(encoded)})
	}

	if _, err := call(map[string]any{"number": invoice.Number, "amount": 500}); err == nil {
		t.Error("a payment over the balance should fail")
	}
	if _, err := call(map[string]any{"number": invoice.Number, "amount": 75, "reference": "3301", "paid_on": "2026-12-02", "memo": "Deposit"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("invoice_payments", db.Values{"invoice_id": invoice.ID, "method": "check", "reference": "3301", "memo": "Deposit"})
	c.AssertDatabaseHas("invoices", db.Values{"id": invoice.ID, "status": invoicing.Open})

	if _, err := call(map[string]any{"invoice_id": invoice.ID, "method": "cash"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("invoices", db.Values{"id": invoice.ID, "status": invoicing.Paid})
}

func TestPartialPaymentsGoToStripeAndTheFinalOneMarksItPaid(t *testing.T) {
	c := tests.New(t, withStripe)
	api := fakeStripe(c, nil)
	invoice := issue(t, c, tests.Client(c))
	path := fmt.Sprintf("/invoices/%d/payments", invoice.ID)

	c.ActingAs(tests.Owner(c)).PostJSON(path, map[string]any{"amount": "90.00", "method": "check", "reference": "1042"})
	api.AssertNotSent(sentTo("/invoices/in_1/pay"))
	api.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return sentTo("/payment_records/report_payment")(req) && data["amount_requested[value]"] == "9000" &&
			data["customer_details[customer]"] == "cus_123" && data["outcome"] == "guaranteed" &&
			data["payment_method_details[custom][display_name]"] == "Check" &&
			data["processor_details[custom][payment_reference]"] == "1042"
	})
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return sentTo("/invoices/in_1/attach_payment")(req) && req.Data()["payment_record"] == "pr_1"
	})

	c.ActingAs(tests.Owner(c)).PostJSON(path, map[string]any{"method": "check"})
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return sentTo("/invoices/in_1/pay")(req) && req.Data()["paid_out_of_band"] == "true"
	})
}

func TestOnlinePaymentsAppearInThePaymentHistory(t *testing.T) {
	c := tests.New(t)
	invoice := issue(t, c, tests.Client(c))

	if err := invoicing.MarkPaid(c.Context(), &invoice); err != nil {
		t.Fatal(err)
	}

	online, err := model.Query[invoicing.Payment]().WhereEq("invoice_id", invoice.ID).First(c.Context())
	if err != nil || online.Method != invoicing.Online || !online.Amount.Equal(numeric.MustParse("190.00")) {
		t.Errorf("the payment is %+v (%v), want 190.00 online", online, err)
	}
	if !invoice.IsPaid() || !invoice.AmountPaid.Equal(numeric.MustParse("190.00")) {
		t.Errorf("the invoice is %q with %s paid, want paid with 190.00", invoice.Status, invoice.AmountPaid)
	}
}

func TestTheInvoicesPageCountsOnlyWhatIsStillOwed(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	partly := issue(t, c, client)
	issue(t, c, client)

	c.ActingAs(owner).PostJSON(fmt.Sprintf("/invoices/%d/payments", partly.ID), map[string]any{
		"amount": "100.00", "method": "check", "paid_on": "2026-12-01",
	}).AssertRedirectContains("/invoices/")

	tests.Page(c.ActingAs(owner).Get("/invoices").AssertOK(), "Invoicing/Index").
		AssertProp("outstanding", "280.00")
}
