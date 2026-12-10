package mailers

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"tradehall/core/deliveries"
	"tradehall/core/settings"
)

// EventsPath is where SendGrid's event webhook posts delivery events.
const EventsPath = "/email/sendgrid/events"

const eventsKey = "mail.events"

// EventSettings is the verification key for SendGrid's signed event webhook. The webhook is off
// until one is set, so nobody can forge a bounce.
type EventSettings struct {
	PublicKey string `json:"public_key"`
	// WebhookID is the SendGrid webhook Settings > Integrations set up, so it can be checked and
	// removed. It's empty for a key pasted by hand.
	WebhookID string `json:"webhook_id"`
	FromEnv   bool   `json:"from_env"`
	URL       string `json:"url"`
}

// CurrentEvents returns the webhook settings: SENDGRID_WEBHOOK_PUBLIC_KEY when set, otherwise the
// key saved on Settings > Email.
func CurrentEvents(ctx context.Context) (EventSettings, error) {
	current := EventSettings{URL: strings.TrimSuffix(config.From(ctx).App.URL, "/") + EventsPath}
	if key := services(ctx).eventsKey; key != "" {
		current.PublicKey, current.FromEnv = key, true
		return current, nil
	}
	saved, _, err := settings.Get[EventSettings](ctx, eventsKey)
	current.PublicKey, current.WebhookID = saved.PublicKey, saved.WebhookID

	return current, err
}

// SaveEvents saves the webhook's verification key, or turns the webhook off when key is empty.
func SaveEvents(ctx context.Context, key string) error {
	if key == "" {
		return settings.Forget(ctx, eventsKey)
	}

	return saveEvents(ctx, EventSettings{PublicKey: key})
}

func saveEvents(ctx context.Context, s EventSettings) error {
	return settings.Put(ctx, eventsKey, EventSettings{PublicKey: s.PublicKey, WebhookID: s.WebhookID})
}

// ParsePublicKey reads the verification key SendGrid shows: base64 DER, with or without PEM armour.
func ParsePublicKey(key string) (*ecdsa.PublicKey, error) {
	key = strings.TrimSpace(key)
	if block, _ := pem.Decode([]byte(key)); block != nil {
		key = base64.StdEncoding.EncodeToString(block.Bytes)
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(key), ""))
	if err != nil {
		return nil, errors.New("the key isn't base64")
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, errors.New("the key isn't a public key")
	}
	public, ok := parsed.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("the key isn't an ECDSA key")
	}

	return public, nil
}

// SignedBySendGrid checks the event webhook's signature: ECDSA over the timestamp header followed
// by the raw body.
func SignedBySendGrid(key *ecdsa.PublicKey, signature, timestamp string, body []byte) bool {
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil || timestamp == "" {
		return false
	}
	digest := sha256.Sum256(append([]byte(timestamp), body...))

	return ecdsa.VerifyASN1(key, digest[:], sig)
}

type sendGridEvent struct {
	Email     string `json:"email"`
	Event     string `json:"event"`
	Timestamp int64  `json:"timestamp"`
	Reason    string `json:"reason"`
	Response  string `json:"response"`
	Type      string `json:"type"`
	// Message is the th_message custom arg on emails about a record.
	Message     string `json:"th_message"`
	MachineOpen bool   `json:"sg_machine_open"`
	URL         string `json:"url"`
}

func storeEvents(r *web.Request) *web.Response {
	current, err := CurrentEvents(r)
	if err != nil {
		return web.Fail(err)
	}
	if current.PublicKey == "" {
		return web.Abort(http.StatusNotFound)
	}
	key, err := ParsePublicKey(current.PublicKey)
	if err != nil {
		return web.Fail(err)
	}

	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 4<<20))
	if err != nil {
		return web.Abort(http.StatusRequestEntityTooLarge)
	}
	if !SignedBySendGrid(key, r.Header.Get("X-Twilio-Email-Event-Webhook-Signature"), r.Header.Get("X-Twilio-Email-Event-Webhook-Timestamp"), body) {
		return web.Abort(http.StatusForbidden)
	}
	var events []sendGridEvent
	if err := json.Unmarshal(body, &events); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	for _, event := range events {
		if err := applyEvent(r, event); err != nil {
			return web.Fail(err)
		}
		if err := trackEvent(r, event); err != nil {
			return web.Fail(err)
		}
	}

	return web.NoContent()
}

func applyEvent(ctx context.Context, e sendGridEvent) error {
	if e.Email == "" {
		return nil
	}
	at := time.Unix(e.Timestamp, 0).UTC()
	record := func(status, detail string) error {
		return deliveries.Record(ctx, deliveries.Email, e.Email, status, detail, at)
	}

	switch e.Event {
	case "delivered":
		return record(deliveries.Delivered, "")
	case "deferred":
		return record(deliveries.Deferred, e.Response)
	case "bounce":
		if e.Type == "blocked" {
			return record(deliveries.Blocked, e.Reason)
		}
		if err := record(deliveries.Bounced, e.Reason); err != nil {
			return err
		}
		return deliveries.Unsubscribe(ctx, deliveries.Email, e.Email, "bounced")
	case "dropped":
		if err := record(deliveries.Dropped, e.Reason); err != nil {
			return err
		}
		if reason := droppedBecause(e.Reason); reason != "" {
			return deliveries.Unsubscribe(ctx, deliveries.Email, e.Email, reason)
		}
	case "spamreport":
		return deliveries.Unsubscribe(ctx, deliveries.Email, e.Email, "reported spam")
	case "unsubscribe", "group_unsubscribe":
		return deliveries.Unsubscribe(ctx, deliveries.Email, e.Email, "unsubscribed")
	case "group_resubscribe":
		return deliveries.Resubscribe(ctx, deliveries.Email, e.Email)
	}

	return nil
}

// droppedBecause names the suppression list SendGrid dropped an email for, if any.
func droppedBecause(reason string) string {
	switch {
	case strings.Contains(reason, "Bounced Address"):
		return "bounced"
	case strings.Contains(reason, "Spam Reporting Address"):
		return "reported spam"
	case strings.Contains(reason, "Unsubscribed Address"):
		return "unsubscribed"
	}

	return ""
}
