package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// tolerance is how old a signed event may be, in seconds, to limit replays.
const tolerance = 300

// Verify checks a Stripe-Signature header against the raw payload, as Stripe documents it: an HMAC
// SHA-256 of "{timestamp}.{payload}" keyed with the endpoint's signing secret.
func Verify(payload []byte, header, secret string, now int64) bool {
	var timestamp int64
	var found bool
	var signatures []string

	for part := range strings.SplitSeq(header, ",") {
		key, value, ok := strings.Cut(part, "=")
		switch {
		case !ok:
		case key == "t":
			parsed, err := strconv.ParseInt(value, 10, 64)
			timestamp, found = parsed, err == nil
		case key == "v1":
			signatures = append(signatures, value)
		}
	}

	if !found || secret == "" || max(now-timestamp, timestamp-now) > tolerance {
		return false
	}

	expected := mac(payload, secret, timestamp)
	for _, signature := range signatures {
		decoded, err := hex.DecodeString(signature)
		if err == nil && hmac.Equal(decoded, expected) {
			return true
		}
	}

	return false
}

// Sign signs a payload the way Stripe does, for tests and local tooling.
func Sign(payload []byte, secret string, timestamp int64) string {
	return "t=" + strconv.FormatInt(timestamp, 10) + ",v1=" + hex.EncodeToString(mac(payload, secret, timestamp))
}

func mac(payload []byte, secret string, timestamp int64) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	m.Write(payload)

	return m.Sum(nil)
}

func handleEvent(ctx context.Context, event Object) error {
	object, _ := event.Get("data", "object").(map[string]any)

	var err error
	switch kind := event.String("type"); kind {
	case "invoice.paid":
		err = settleStripeInvoice(ctx, object)
	case "invoice.voided":
		err = voidStripeInvoice(ctx, object)
	case "invoice.payment_failed", "invoice.marked_uncollectible":
		err = recordStripeInvoiceEvent(ctx, kind, object)
	case "credit_note.created":
		err = recordCreditNote(ctx, object)
	// Payments started before Stripe Invoicing.
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		_, err = settleCheckout(ctx, object)
	case "payment_intent.succeeded":
		_, err = settlePaymentIntent(ctx, object)
	}

	return err
}
