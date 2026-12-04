package stripe

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"encoding/json/v2"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/modules/invoicing"
)

// clientOf is the client a portal user belongs to. Staff have no portal billing.
func clientOf(r *web.Request) (*models.User, int64, *web.Response) {
	user := models.CurrentUser(r)
	if user.ClientID == nil {
		return user, 0, web.Abort(http.StatusNotFound)
	}

	return user, *user.ClientID, nil
}

// portalInvoice loads the route's invoice when it belongs to the signed-in contact's client.
func portalInvoice(r *web.Request) (invoicing.Invoice, *web.Response) {
	invoice, err := model.FromRoute[invoicing.Invoice](r, "invoice")
	if err != nil {
		return invoice, web.Fail(err)
	}
	if !models.CurrentUser(r).BelongsToClient(invoice.ClientID) {
		return invoice, web.Abort(http.StatusNotFound)
	}

	return invoice, nil
}

func portalInvoicePath(invoice invoicing.Invoice) string {
	return fmt.Sprintf("/portal/invoices/%d", invoice.ID)
}

// storeCheckout sends the client to Stripe's hosted Checkout page for the invoice.
func storeCheckout(r *web.Request) *web.Response {
	invoice, failed := portalInvoice(r)
	if failed != nil {
		return failed
	}

	if invoice.IsPaid() {
		inertia.Flash(r, "toast", "This invoice is already paid.")
		return inertia.Location(portalInvoicePath(invoice))
	}

	checkoutURL, err := startCheckout(r, invoice)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(checkoutURL)
}

type Returned struct {
	SessionID *string `json:"session_id"`
}

// showCheckout is where Stripe sends the client back after paying. It settles the payment right
// away instead of waiting for the webhook, which settles it too if this page is never reached.
func showCheckout(r *web.Request) *web.Response {
	invoice, failed := portalInvoice(r)
	if failed != nil {
		return failed
	}

	returned, err := r.Query[Returned]()
	if err != nil {
		return web.Fail(err)
	}

	if returned.SessionID != nil && strings.HasPrefix(*returned.SessionID, "cs_") {
		session, err := get(r, "/checkout/sessions/"+*returned.SessionID, map[string][]string{"expand[]": {"payment_intent"}})
		if err != nil {
			return web.Fail(asBadGateway(err))
		}

		if session.String("metadata", "tradehall_invoice_id") == strconv.FormatInt(invoice.ID, 10) {
			settled, err := settleCheckout(r, session)
			if err != nil {
				return web.Fail(err)
			}
			if settled != nil {
				inertia.Flash(r, "toast", "Thank you. Your payment went through.")
			}
		}
	}

	return web.Redirect(portalInvoicePath(invoice))
}

// showBilling is the portal's billing page: saved cards and the autopay setting.
func showBilling(r *web.Request) *web.Response {
	_, clientID, failed := clientOf(r)
	if failed != nil {
		return failed
	}

	configured := laravel.ServicesOf[*Stripe](r).configured()
	saved := []Card{}
	autopay := false

	customer, err := model.Query[Customer]().WhereEq("client_id", clientID).First(r)
	switch {
	case db.IsNotFound(err):
	case err != nil:
		return web.Fail(err)
	default:
		autopay = customer.Autopay
		if configured {
			if saved, err = cards(r, customer); err != nil {
				return web.Fail(err)
			}
		}
	}

	return inertia.Render("Stripe/Billing", inertia.Props{"configured": configured, "cards": saved, "autopay": autopay})
}

// manageCards opens Stripe's customer portal so the client can add, remove, or update cards.
func manageCards(r *web.Request) *web.Response {
	_, clientID, failed := clientOf(r)
	if failed != nil {
		return failed
	}

	portalURL, err := manageCardsURL(r, clientID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(portalURL)
}

type AutopayChange struct {
	Enabled bool `json:"enabled"`
}

func updateAutopay(r *web.Request) *web.Response {
	user, clientID, failed := clientOf(r)
	if failed != nil {
		return failed
	}

	input, err := r.Bind[AutopayChange]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := SetAutopay(r, clientID, input.Enabled, user); err != nil {
		return web.Fail(err)
	}

	message := "Autopay is off."
	if input.Enabled {
		message = "Autopay is on. New invoices will be charged to your saved card."
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/portal/billing")
}

// storeWebhook receives Stripe's events. Stripe retries anything that isn't a 2xx, so a failure
// here is safe.
func storeWebhook(r *web.Request) *web.Response {
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	signature := r.Header.Get("Stripe-Signature")
	if err != nil || signature == "" {
		return web.Abort(http.StatusBadRequest)
	}

	if !Verify(payload, signature, settings(r).WebhookSecret, date.Now(r).Unix()) {
		return web.Abort(http.StatusBadRequest)
	}

	var event Object
	if err := json.Unmarshal(payload, &event); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if err := handleEvent(r, event); err != nil {
		return web.Fail(err)
	}

	return web.Text("ok")
}
