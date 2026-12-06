package feature_test

import (
	"encoding/json/v2"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/invoicing"
	"tradehall/modules/stripe"
	"tradehall/tests"
)

const (
	webhookSecret = "whsec_test"
	hostedURL     = "https://invoice.stripe.com/i/acct_1/in_1"
	pdfURL        = "https://pay.stripe.com/invoice/acct_1/in_1/pdf"
)

var withStripe = laraveltest.Env(map[string]string{"STRIPE_SECRET": "sk_test_123", "STRIPE_WEBHOOK_SECRET": webhookSecret})

func sendWebhook(c *laraveltest.Client, event map[string]any, secret string) {
	payload, _ := json.Marshal(event)
	c.WithHeader("Stripe-Signature", stripe.Sign(payload, secret, time.Now().Unix())).
		PostBody("/stripe/webhook", "application/json", payload)
}

// fakeStripe answers the calls that build and finalize a Stripe invoice. The finalized invoice
// has $14.50 of tax on the $190.00 test invoice.
func fakeStripe(c *laraveltest.Client, invoices httpclienttest.Answer) *httpclienttest.Fake {
	if invoices == nil {
		invoices = httpclienttest.JSON(map[string]string{"id": "in_1", "status": "draft"})
	}

	return httpclienttest.New(c).
		PreventStrayRequests().
		Respond("api.stripe.com/v1/customers", httpclienttest.JSON(map[string]string{"id": "cus_123"})).
		Respond("api.stripe.com/v1/customers/cus_123/payment_methods*", httpclienttest.JSON(map[string]any{
			"data": []map[string]any{{"id": "pm_1", "card": map[string]any{"brand": "visa", "last4": "4242", "exp_month": 12, "exp_year": 2030}}},
		})).
		Respond("api.stripe.com/v1/invoiceitems", httpclienttest.JSON(map[string]string{"id": "ii_1"})).
		Respond("api.stripe.com/v1/invoices/in_1/finalize", httpclienttest.JSON(map[string]any{
			"id": "in_1", "status": "open", "hosted_invoice_url": hostedURL, "invoice_pdf": pdfURL,
			"total": 20450, "total_excluding_tax": 19000,
		})).
		Respond("api.stripe.com/v1/invoices/in_1/pay", httpclienttest.JSON(map[string]string{"id": "in_1", "status": "paid"})).
		Respond("api.stripe.com/v1/invoices/in_1/void", httpclienttest.JSON(map[string]string{"id": "in_1", "status": "void"})).
		Respond("api.stripe.com/v1/payment_records/report_payment", httpclienttest.JSON(map[string]string{"id": "pr_1"})).
		Respond("api.stripe.com/v1/invoices/in_1/attach_payment", httpclienttest.JSON(map[string]string{"id": "in_1", "status": "open"})).
		Respond("api.stripe.com/v1/invoices", invoices)
}

func sentTo(path string) func(req *httpclienttest.Request) bool {
	return func(req *httpclienttest.Request) bool {
		return req.Method == "POST" && req.URL == "https://api.stripe.com/v1"+path
	}
}

func TestIssuedInvoicesAreSentAndTaxedByStripe(t *testing.T) {
	c := tests.New(t, withStripe, laraveltest.Env(map[string]string{"STRIPE_TAX": "true"}))
	mails := mailtest.New(c)
	api := fakeStripe(c, nil)
	client := tests.Client(c)
	tests.ContactOf(c, client)

	invoice := issue(t, c, client)

	api.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return sentTo("/invoices")(req) && data["number"] == invoice.Number && data["collection_method"] == "send_invoice" &&
			data["days_until_due"] == "30" && data["automatic_tax[enabled]"] == "true" &&
			req.HasHeader("Idempotency-Key", fmt.Sprintf("tradehall-invoice-%d", invoice.ID))
	})
	api.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return sentTo("/invoiceitems")(req) && data["invoice"] == "in_1" && data["amount"] == "19000" &&
			data["description"] == "Tune-up (2 x $95.00)"
	})
	api.AssertSent(sentTo("/invoices/in_1/finalize"))
	c.AssertDatabaseHas("stripe_invoices", db.Values{"invoice_id": invoice.ID, "stripe_id": "in_1", "status": stripe.Open, "lines_added": 1, "hosted_url": hostedURL})

	synced, err := model.Find[invoicing.Invoice](c.Context(), invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !synced.Tax.Equal(numeric.MustParse("14.50")) || synced.PDFURL == nil || *synced.PDFURL != pdfURL {
		t.Errorf("the invoice kept tax %s and PDF %v from Stripe", synced.Tax, synced.PDFURL)
	}

	// Stripe emails the invoice, so Tradehall doesn't.
	mails.AssertQueuedTimes[invoicing.IssuedMail](0)
}

func TestContactsPayOnStripesInvoicePage(t *testing.T) {
	c := tests.New(t, withStripe)
	mails := mailtest.New(c)
	api := fakeStripe(c, nil)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	invoice := issue(t, c, client)

	res := c.ActingAs(contact).WithoutRedirects().Post(fmt.Sprintf("/portal/invoices/%d/pay", invoice.ID), nil)
	if location := res.Header.Get("Location"); location != hostedURL {
		t.Fatalf("paying sent the browser to %q", location)
	}

	sendWebhook(c, map[string]any{
		"id": "evt_1", "type": "invoice.paid",
		"data": map[string]any{"object": map[string]any{"id": "in_1", "object": "invoice", "status": "paid"}},
	}, webhookSecret)

	paid, err := model.Find[invoicing.Invoice](c.Context(), invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !paid.IsPaid() {
		t.Error("the webhook didn't mark the invoice paid")
	}
	c.AssertDatabaseHas("stripe_invoices", db.Values{"stripe_id": "in_1", "status": stripe.PaidOnStripe})
	api.AssertNotSent(sentTo("/invoices/in_1/pay"))
	mails.AssertQueuedTimes[invoicing.ReceiptMail](0)
}

func TestStripeChargesAutopayInvoicesToTheSavedCard(t *testing.T) {
	c := tests.New(t, withStripe)
	api := fakeStripe(c, nil)
	client := tests.Client(c)
	customer := stripe.Customer{ClientID: client.ID, CustomerID: "cus_123", Autopay: true}
	if err := model.Create(c.Context(), &customer); err != nil {
		t.Fatal(err)
	}

	issue(t, c, client)

	api.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return sentTo("/invoices")(req) && data["collection_method"] == "charge_automatically" &&
			data["default_payment_method"] == "pm_1" && data["days_until_due"] == nil
	})
}

func TestPaymentsRecordedInTradehallStopStripeReminders(t *testing.T) {
	c := tests.New(t, withStripe)
	api := fakeStripe(c, nil)
	invoice := issue(t, c, tests.Client(c))

	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/invoices/%d/payments", invoice.ID), map[string]any{"method": "check"})

	api.AssertSent(func(req *httpclienttest.Request) bool {
		return sentTo("/invoices/in_1/pay")(req) && req.Data()["paid_out_of_band"] == "true"
	})
	c.AssertDatabaseHas("stripe_invoices", db.Values{"stripe_id": "in_1", "status": stripe.PaidOnStripe})
}

func TestVoidingAnInvoiceVoidsItOnStripe(t *testing.T) {
	c := tests.New(t, withStripe)
	api := fakeStripe(c, nil)
	invoice := issue(t, c, tests.Client(c))

	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/invoices/%d/void", invoice.ID), map[string]any{"reason": "Duplicate"})

	api.AssertSent(sentTo("/invoices/in_1/void"))
	c.AssertDatabaseHas("stripe_invoices", db.Values{"stripe_id": "in_1", "status": stripe.Void})
	c.AssertDatabaseHas("invoices", db.Values{"id": invoice.ID, "status": invoicing.Void})
}

func TestAnInvoiceVoidedInStripeIsVoidedInTradehall(t *testing.T) {
	c := tests.New(t, withStripe)
	api := fakeStripe(c, nil)
	invoice := issue(t, c, tests.Client(c))

	sendWebhook(c, map[string]any{
		"id": "evt_3", "type": "invoice.voided",
		"data": map[string]any{"object": map[string]any{"id": "in_1", "object": "invoice", "status": "void"}},
	}, webhookSecret)

	c.AssertDatabaseHas("invoices", db.Values{"id": invoice.ID, "status": invoicing.Void, "void_reason": "Voided in Stripe"})
	api.AssertNotSent(sentTo("/invoices/in_1/void"))
}

func TestAnInvoiceStripeRefusesIsFlaggedAndRetriedWhenPaid(t *testing.T) {
	c := tests.New(t, withStripe)
	refusal := httpclienttest.JSON(map[string]any{"error": map[string]string{"message": "The customer's location isn't recognized."}}).WithStatus(400)
	fakeStripe(c, httpclienttest.NewSequence(refusal).WhenEmpty(httpclienttest.JSON(map[string]string{"id": "in_1"})))
	client := tests.Client(c)
	invoice := issue(t, c, client)

	c.AssertDatabaseMissing("stripe_invoices", db.Values{"invoice_id": invoice.ID})
	exists, err := model.Query[models.Activity]().WhereEq("client_id", client.ID).
		WhereEq("description", fmt.Sprintf("Stripe couldn't send %s: The customer's location isn't recognized.", invoice.Number)).
		Exists(c.Context())
	if err != nil || !exists {
		t.Fatalf("staff weren't told Stripe refused the invoice (%v)", err)
	}

	res := c.ActingAs(tests.ContactOf(c, client)).WithoutRedirects().Post(fmt.Sprintf("/portal/invoices/%d/pay", invoice.ID), nil)
	if location := res.Header.Get("Location"); location != hostedURL {
		t.Fatalf("paying sent the browser to %q", location)
	}
}

func TestCreditNotesShowOnTheClientsTimeline(t *testing.T) {
	c := tests.New(t, withStripe)
	fakeStripe(c, nil)
	client := tests.Client(c)
	invoice := issue(t, c, client)

	sendWebhook(c, map[string]any{
		"id": "evt_2", "type": "credit_note.created",
		"data": map[string]any{"object": map[string]any{"id": "cn_1", "object": "credit_note", "number": "CN-0001", "invoice": "in_1", "total": 5000}},
	}, webhookSecret)

	exists, err := model.Query[models.Activity]().WhereEq("client_id", client.ID).
		WhereEq("description", "Credit note CN-0001 for $50.00 issued on "+invoice.Number).
		Exists(c.Context())
	if err != nil || !exists {
		t.Fatalf("the credit note isn't on the timeline (%v)", err)
	}
}

func TestCheckoutsStartedBeforeStripeInvoicingStillSettle(t *testing.T) {
	c := tests.New(t, withStripe)
	fakeStripe(c, nil)
	invoice := issue(t, c, tests.Client(c))
	payment := stripe.Payment{InvoiceID: invoice.ID, Kind: stripe.Checkout, StripeID: "cs_test_1", Amount: invoice.Total}
	if err := model.Create(c.Context(), &payment); err != nil {
		t.Fatal(err)
	}

	sendWebhook(c, map[string]any{
		"id": "evt_1", "type": "checkout.session.completed",
		"data": map[string]any{"object": map[string]any{"id": "cs_test_1", "object": "checkout.session", "payment_status": "paid"}},
	}, webhookSecret)

	paid, err := model.Find[invoicing.Invoice](c.Context(), invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !paid.IsPaid() {
		t.Error("the webhook didn't mark the invoice paid")
	}
	c.AssertDatabaseHas("stripe_payments", db.Values{"stripe_id": "cs_test_1", "status": stripe.Succeeded})
}

func TestWebhooksWithABadSignatureAreRefused(t *testing.T) {
	c := tests.New(t, withStripe)
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1"}}}`)

	c.WithHeader("Stripe-Signature", stripe.Sign(payload, "whsec_wrong", time.Now().Unix())).
		PostBody("/stripe/webhook", "application/json", payload).AssertBadRequest()
	c.WithHeader("Stripe-Signature", stripe.Sign(payload, webhookSecret, time.Now().Add(-time.Hour).Unix())).
		PostBody("/stripe/webhook", "application/json", payload).AssertBadRequest()
	c.WithHeader("Stripe-Signature", stripe.Sign(payload, webhookSecret, time.Now().Unix())).
		PostBody("/stripe/webhook", "application/json", payload).AssertOK()
}

func TestPayingOnlineIsOffUntilStripeIsSetUp(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	client := tests.Client(c)
	tests.ContactOf(c, client)
	invoice := issue(t, c, client)

	// Without Stripe, Tradehall emails the invoice itself.
	mails.AssertQueuedTimes[invoicing.IssuedMail](1)
	c.ActingAs(tests.ContactOf(c, client)).Post(fmt.Sprintf("/portal/invoices/%d/pay", invoice.ID), nil).AssertStatus(503)
}
