package feature_test

import (
	"encoding/json/v2"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/modules/invoicing"
	"tradehall/modules/stripe"
	"tradehall/tests"
)

const webhookSecret = "whsec_test"

var withStripe = laraveltest.Env(map[string]string{"STRIPE_SECRET": "sk_test_123", "STRIPE_WEBHOOK_SECRET": webhookSecret})

func sendWebhook(c *laraveltest.Client, event map[string]any, secret string) {
	payload, _ := json.Marshal(event)
	c.WithHeader("Stripe-Signature", stripe.Sign(payload, secret, time.Now().Unix())).
		PostBody("/stripe/webhook", "application/json", payload)
}

func TestContactsPayOnStripeCheckout(t *testing.T) {
	c := tests.New(t, withStripe)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	invoice := issue(t, c, client)

	api := httpclienttest.New(c).
		Respond("api.stripe.com/v1/customers", httpclienttest.JSON(map[string]string{"id": "cus_123"})).
		Respond("api.stripe.com/v1/checkout/sessions", httpclienttest.JSON(map[string]string{
			"id": "cs_test_1", "url": "https://checkout.stripe.com/c/pay/cs_test_1",
		}))

	res := c.ActingAs(contact).WithoutRedirects().Post(fmt.Sprintf("/portal/invoices/%d/checkout", invoice.ID), nil)
	if location := res.Header.Get("Location"); location != "https://checkout.stripe.com/c/pay/cs_test_1" {
		t.Fatalf("checkout sent the browser to %q", location)
	}
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasHeader("Authorization", "Bearer sk_test_123") && req.Data()["client_reference_id"] != nil
	})
	c.AssertDatabaseHas("stripe_payments", db.Values{"invoice_id": invoice.ID, "stripe_id": "cs_test_1", "status": stripe.Pending})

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

func TestCheckoutIsOffUntilStripeIsSetUp(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	invoice := issue(t, c, client)

	c.ActingAs(tests.ContactOf(c, client)).Post(fmt.Sprintf("/portal/invoices/%d/checkout", invoice.ID), nil).AssertStatus(503)
}
