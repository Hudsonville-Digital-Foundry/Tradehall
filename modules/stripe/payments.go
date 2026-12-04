package stripe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"tradehall/core/activity"
	"tradehall/core/models"
	"tradehall/modules/invoicing"
)

// customerFor returns the client's Stripe customer, creating it on first use.
func customerFor(ctx context.Context, clientID int64) (Customer, error) {
	customer, err := model.Query[Customer]().WhereEq("client_id", clientID).First(ctx)
	if !db.IsNotFound(err) {
		return customer, err
	}

	client, err := model.Find[models.Client](ctx, clientID)
	if err != nil {
		return customer, err
	}

	params := url.Values{"name": {client.Name}, "metadata[tradehall_client_id]": {id(client.ID)}}
	if client.Email != nil {
		params.Set("email", *client.Email)
	}
	created, err := post(ctx, "/customers", params, "")
	if err != nil {
		return customer, asBadGateway(err)
	}
	stripeID, err := idOf(created)
	if err != nil {
		return customer, err
	}

	customer = Customer{ClientID: clientID, CustomerID: stripeID}

	return customer, model.Create(ctx, &customer)
}

// startCheckout starts a hosted Checkout page for the invoice and returns its URL.
//
// Checkout offers to save the card and pre-fills cards saved before. When the client has autopay
// on, the card is saved for off-session use so later invoices can be charged automatically.
func startCheckout(ctx context.Context, invoice invoicing.Invoice) (string, error) {
	customer, err := customerFor(ctx, invoice.ClientID)
	if err != nil {
		return "", err
	}

	params := url.Values{
		"mode":                                                {"payment"},
		"customer":                                            {customer.CustomerID},
		"client_reference_id":                                 {id(invoice.ID)},
		"metadata[tradehall_invoice_id]":                      {id(invoice.ID)},
		"line_items[0][quantity]":                             {"1"},
		"line_items[0][price_data][currency]":                 {settings(ctx).Currency},
		"line_items[0][price_data][unit_amount]":              {strconv.FormatInt(cents(invoice.Total), 10)},
		"line_items[0][price_data][product_data][name]":       {"Invoice " + invoice.Number},
		"payment_intent_data[metadata][tradehall_invoice_id]": {id(invoice.ID)},
		"saved_payment_method_options[payment_method_save]":   {"enabled"},
		"success_url":                                         {urls.To(ctx, fmt.Sprintf("/portal/invoices/%d/checkout", invoice.ID)) + "?session_id={CHECKOUT_SESSION_ID}"},
		"cancel_url":                                          {urls.To(ctx, fmt.Sprintf("/portal/invoices/%d", invoice.ID))},
	}
	if customer.Autopay {
		params.Set("payment_intent_data[setup_future_usage]", "off_session")
	}

	session, err := post(ctx, "/checkout/sessions", params, "")
	if err != nil {
		return "", asBadGateway(err)
	}
	sessionID, err := idOf(session)
	if err != nil {
		return "", err
	}

	err = model.Create(ctx, &Payment{InvoiceID: invoice.ID, Kind: Checkout, StripeID: sessionID, Amount: invoice.Total})
	if err != nil {
		return "", err
	}

	checkoutURL := session.String("url")
	if checkoutURL == "" {
		return "", &web.Error{Status: http.StatusBadGateway, Message: "Stripe didn't return a Checkout URL."}
	}

	return checkoutURL, nil
}

// settleCheckout settles a Checkout Session once Stripe reports it paid. It is safe to call from
// both the return page and the webhook. It returns nil when there was nothing to settle.
func settleCheckout(ctx context.Context, session Object) (*invoicing.Invoice, error) {
	if session.String("payment_status") != "paid" {
		return nil, nil
	}

	return settleByStripeID(ctx, session)
}

// settlePaymentIntent settles an autopay PaymentIntent once Stripe reports it succeeded.
func settlePaymentIntent(ctx context.Context, intent Object) (*invoicing.Invoice, error) {
	if intent.String("status") != "succeeded" {
		return nil, nil
	}

	return settleByStripeID(ctx, intent)
}

func settleByStripeID(ctx context.Context, object Object) (*invoicing.Invoice, error) {
	stripeID, err := idOf(object)
	if err != nil {
		return nil, err
	}

	payment, err := model.Query[Payment]().WhereEq("stripe_id", stripeID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	invoice, err := settle(ctx, &payment)
	if err != nil {
		return nil, err
	}

	return &invoice, nil
}

func settle(ctx context.Context, payment *Payment) (invoicing.Invoice, error) {
	invoice, err := model.Find[invoicing.Invoice](ctx, payment.InvoiceID)
	if err != nil || payment.Status == Succeeded {
		return invoice, err
	}

	if err := model.Update(ctx, payment, db.Values{"status": Succeeded}); err != nil {
		return invoice, err
	}
	if invoice.IsPaid() {
		return invoice, nil
	}

	if err := invoicing.MarkPaid(ctx, &invoice); err != nil {
		return invoice, err
	}

	description := invoice.Number + " paid online by card"
	if payment.Kind == Autopay {
		description = invoice.Number + " paid automatically with the card on file"
	}
	_, err = activity.Record(ctx, activity.Entry{
		ClientID:        invoice.ClientID,
		Module:          "stripe",
		Description:     description,
		URL:             fmt.Sprintf("/invoices/%d", invoice.ID),
		VisibleToClient: true,
	})

	return invoice, err
}

// ChargeAutopay charges the client's most recently saved card for the invoice, when the client
// turned on autopay. A decline leaves the invoice open for the client to pay by hand.
func ChargeAutopay(ctx context.Context, invoice invoicing.Invoice) error {
	customer, err := model.Query[Customer]().WhereEq("client_id", invoice.ClientID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if !customer.Autopay || invoice.IsPaid() {
		return nil
	}

	saved, err := cards(ctx, customer)
	if err != nil {
		return err
	}
	if len(saved) == 0 {
		return recordFailure(ctx, invoice, fmt.Sprintf("autopay-%d", invoice.ID), "There's no saved card.")
	}

	key := fmt.Sprintf("tradehall-autopay-invoice-%d", invoice.ID)
	intent, err := post(ctx, "/payment_intents", url.Values{
		"amount":                         {strconv.FormatInt(cents(invoice.Total), 10)},
		"currency":                       {settings(ctx).Currency},
		"customer":                       {customer.CustomerID},
		"payment_method":                 {saved[0].ID},
		"off_session":                    {"true"},
		"confirm":                        {"true"},
		"description":                    {"Invoice " + invoice.Number},
		"metadata[tradehall_invoice_id]": {id(invoice.ID)},
	}, key)

	var refused *Refused
	if errors.As(err, &refused) {
		stripeID := refused.Body.String("error", "payment_intent", "id")
		if stripeID == "" {
			stripeID = key
		}

		return recordFailure(ctx, invoice, stripeID, refused.Message)
	} else if err != nil {
		return err
	}

	intentID, err := idOf(intent)
	if err != nil {
		return err
	}
	payment := Payment{InvoiceID: invoice.ID, Kind: Autopay, StripeID: intentID, Amount: invoice.Total}
	if err := model.Create(ctx, &payment); err != nil {
		return err
	}
	if intent.String("status") == "succeeded" {
		_, err = settle(ctx, &payment)
	}

	return err
}

func recordFailure(ctx context.Context, invoice invoicing.Invoice, stripeID, message string) error {
	exists, err := model.Query[Payment]().WhereEq("stripe_id", stripeID).Exists(ctx)
	if err != nil || exists {
		return err
	}

	err = model.Create(ctx, &Payment{
		InvoiceID:      invoice.ID,
		Kind:           Autopay,
		StripeID:       stripeID,
		Amount:         invoice.Total,
		Status:         Failed,
		FailureMessage: &message,
	})
	if err != nil {
		return err
	}

	_, err = activity.Record(ctx, activity.Entry{
		ClientID:        invoice.ClientID,
		Module:          "stripe",
		Description:     fmt.Sprintf("Automatic payment for %s failed: %s", invoice.Number, message),
		URL:             fmt.Sprintf("/invoices/%d", invoice.ID),
		VisibleToClient: true,
	})

	return err
}

// SetAutopay turns autopay on or off. Turning it on is the client's consent to charge their saved
// card for each new invoice, so the time and the contact who agreed are kept.
func SetAutopay(ctx context.Context, clientID int64, enabled bool, by *models.User) (Customer, error) {
	customer, err := customerFor(ctx, clientID)
	if err != nil {
		return customer, err
	}

	values := db.Values{"autopay": false}
	if enabled {
		values = db.Values{"autopay": true, "autopay_enabled_at": date.Now(ctx), "autopay_enabled_by": by.ID}
	}

	return customer, model.Update(ctx, &customer, values)
}

// manageCardsURL opens Stripe's hosted customer portal, where the client adds, removes, and
// updates cards.
func manageCardsURL(ctx context.Context, clientID int64) (string, error) {
	customer, err := customerFor(ctx, clientID)
	if err != nil {
		return "", err
	}

	session, err := post(ctx, "/billing_portal/sessions", url.Values{
		"customer":   {customer.CustomerID},
		"return_url": {urls.To(ctx, "/portal/billing")},
	}, "")
	if err != nil {
		return "", asBadGateway(err)
	}

	portalURL := session.String("url")
	if portalURL == "" {
		return "", &web.Error{Status: http.StatusBadGateway, Message: "Stripe didn't return a portal URL."}
	}

	return portalURL, nil
}

type Card struct {
	ID       string `json:"id"`
	Brand    string `json:"brand"`
	Last4    string `json:"last4"`
	ExpMonth int64  `json:"exp_month"`
	ExpYear  int64  `json:"exp_year"`
}

// cards are the customer's saved cards, newest first.
func cards(ctx context.Context, customer Customer) ([]Card, error) {
	list, err := get(ctx, "/customers/"+customer.CustomerID+"/payment_methods", url.Values{"type": {"card"}, "limit": {"10"}})
	if err != nil {
		return nil, asBadGateway(err)
	}

	saved := []Card{}
	methods, _ := list.Get("data").([]any)
	for _, entry := range methods {
		method, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		object := Object(method)
		card := Card{
			ID:       object.String("id"),
			Brand:    object.String("card", "brand"),
			Last4:    object.String("card", "last4"),
			ExpMonth: number(object.Get("card", "exp_month")),
			ExpYear:  number(object.Get("card", "exp_year")),
		}
		if card.Brand == "" {
			card.Brand = "card"
		}
		saved = append(saved, card)
	}

	return saved, nil
}

func number(value any) int64 {
	if n, ok := value.(float64); ok {
		return int64(n)
	}

	return 0
}

// cents converts an amount to Stripe's integer amount in the currency's smallest unit.
func cents(amount numeric.Decimal) int64 {
	whole, _ := strconv.ParseInt(amount.Mul(numeric.FromInt(100)).Round(0).String(), 10, 64)

	return whole
}

func idOf(object Object) (string, error) {
	stripeID := object.String("id")
	if stripeID == "" {
		return "", &web.Error{Status: http.StatusBadGateway, Message: "Stripe returned an object without an ID."}
	}

	return stripeID, nil
}

func id(n int64) string {
	return strconv.FormatInt(n, 10)
}
