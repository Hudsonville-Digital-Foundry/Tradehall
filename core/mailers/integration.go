package mailers

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"go.laravel.com/httpclient"

	"tradehall/core/access"
	"tradehall/core/integrations"
)

const sendGridAPI = "https://api.sendgrid.com"

// Integration is the SendGrid card on Settings > Integrations. Connecting checks the API key,
// sends Tradehall's email through it, and turns on SendGrid's signed event webhook, saving its
// verification key, so bounces and unsubscribes show on contacts without copying anything by hand.
func Integration() integrations.Integration {
	return integrations.Integration{
		Key:        "sendgrid",
		Name:       "SendGrid",
		Summary:    "Send Tradehall's email through SendGrid, and see bounces and unsubscribes on contacts.",
		Icon:       "mail",
		Permission: access.Email,
		EnvVar:     "MAIL_MAILER",
		Guide: []string{
			"In SendGrid, verify your domain under Settings > Sender Authentication, so email from it isn't marked as spam.",
			"Under Settings > API Keys, create a key with Full Access, or Restricted Access with Mail Send and Mail Settings > Event Webhook turned on.",
			"Paste it here. Tradehall checks it, sends email through it, and sets up the delivery events webhook.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/sending-email.md",
		Fields: []integrations.Field{
			{Key: "api_key", Label: "API key", Kind: integrations.Secret, Placeholder: "SG.…", Hint: "Starts with SG."},
		},
		Status:     sendGridStatus,
		Connect:    connectSendGrid,
		Test:       testSendGrid,
		Disconnect: disconnectSendGrid,
	}
}

func sendGridStatus(ctx context.Context) (integrations.Status, error) {
	current, err := Current(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	events, err := CurrentEvents(ctx)
	if err != nil {
		return integrations.Status{}, err
	}

	status := integrations.Status{
		FromEnv: current.FromEnv,
		Saved:   map[string]bool{"api_key": current.HasSendGridKey},
	}
	if current.FromEnv {
		status.Connected = current.Mailer == SendGrid
		status.Facts = append(status.Facts, integrations.Fact{Label: "Mailer", Value: current.Mailer + " (MAIL_MAILER)"})
	} else if current.Mailer == SendGrid && current.SendGridKey != "" {
		status.Connected = true
		status.Account = "API key " + integrations.Hint(current.SendGridKey)
	}
	if status.Connected {
		status.Facts = append(status.Facts, integrations.Fact{Label: "Sends from", Value: current.FromAddress})
	}
	switch {
	case events.PublicKey != "" && events.FromEnv:
		status.Facts = append(status.Facts, integrations.Fact{Label: "Delivery events", Value: "On (SENDGRID_WEBHOOK_PUBLIC_KEY)"})
	case events.PublicKey != "":
		status.Facts = append(status.Facts, integrations.Fact{Label: "Delivery events", Value: "On, to " + events.URL})
	case status.Connected:
		status.Facts = append(status.Facts, integrations.Fact{Label: "Delivery events", Value: "Off"})
	}

	return status, nil
}

func connectSendGrid(ctx context.Context, values integrations.Values) (string, error) {
	current, err := Current(ctx)
	if err != nil {
		return "", err
	}
	if current.FromEnv {
		return "", integrations.ErrFromEnv
	}
	key := cmp.Or(values.Get("api_key"), current.SendGridKey)
	if key == "" {
		return "", integrations.Refuse("api_key", "Paste a SendGrid API key.")
	}
	if err := (&SendGridTransport{Key: key}).Check(ctx); err != nil {
		return "", integrations.Refuse("api_key", "SendGrid didn't accept the key, so nothing was saved: "+err.Error())
	}

	current.Mailer, current.SendGridKey = SendGrid, key
	if err := Save(ctx, current); err != nil {
		return "", err
	}

	events, err := CurrentEvents(ctx)
	if err != nil {
		return "", err
	}
	if events.FromEnv {
		return "Email now goes through SendGrid.", nil
	}
	if err := setUpEventWebhook(ctx, key, events.URL); err != nil {
		return "Email now goes through SendGrid, but delivery events couldn't be turned on: " + err.Error(), nil
	}

	return "Email now goes through SendGrid, and delivery events are on.", nil
}

type sendGridWebhook struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}

// eventWebhookSettings turns on the events Tradehall records. Opens and clicks only come for emails
// that asked SendGrid to track them, which Tradehall does only with tracking on.
func eventWebhookSettings(target string) map[string]any {
	return map[string]any{
		"enabled": true, "url": target, "friendly_name": "Tradehall",
		"delivered": true, "deferred": true, "bounce": true, "dropped": true, "spam_report": true,
		"unsubscribe": true, "group_unsubscribe": true, "group_resubscribe": true,
		"processed": false, "open": true, "click": true,
	}
}

// setUpEventWebhook points a SendGrid event webhook at Tradehall, reusing one that already
// posts here, turns on its signature, and saves the key that verifies it.
func setUpEventWebhook(ctx context.Context, key, target string) error {
	var all struct {
		Webhooks []sendGridWebhook `json:"webhooks"`
	}
	if err := sendGridCall(ctx, key, http.MethodGet, "/v3/user/webhooks/event/settings/all", nil, &all); err != nil {
		return err
	}

	var hook sendGridWebhook
	for _, existing := range all.Webhooks {
		if existing.URL == target {
			hook = existing
			break
		}
	}
	if hook.ID == "" {
		if err := sendGridCall(ctx, key, http.MethodPost, "/v3/user/webhooks/event/settings", eventWebhookSettings(target), &hook); err != nil {
			return err
		}
	} else if err := sendGridCall(ctx, key, http.MethodPatch, "/v3/user/webhooks/event/settings/"+url.PathEscape(hook.ID), eventWebhookSettings(target), &hook); err != nil {
		return err
	}

	var signed struct {
		PublicKey string `json:"public_key"`
	}
	if err := sendGridCall(ctx, key, http.MethodPatch, "/v3/user/webhooks/event/settings/signed/"+url.PathEscape(hook.ID), map[string]any{"enabled": true}, &signed); err != nil {
		return err
	}
	if _, err := ParsePublicKey(signed.PublicKey); err != nil {
		return fmt.Errorf("SendGrid's verification key didn't parse: %w", err)
	}

	return saveEvents(ctx, EventSettings{PublicKey: signed.PublicKey, WebhookID: hook.ID})
}

func testSendGrid(ctx context.Context, _ string) (string, error) {
	current, err := Current(ctx)
	if err != nil {
		return "", err
	}
	if current.Mailer != SendGrid || current.SendGridKey == "" {
		if current.FromEnv {
			return "The environment chooses the mailer. Send a test email from Settings > Email.", nil
		}
		return "", errors.New("SendGrid isn't connected")
	}
	if err := (&SendGridTransport{Key: current.SendGridKey}).Check(ctx); err != nil {
		return "", err
	}

	events, err := CurrentEvents(ctx)
	if err != nil {
		return "", err
	}
	if events.WebhookID == "" {
		return "The API key works and may send email.", nil
	}
	var hook sendGridWebhook
	if err := sendGridCall(ctx, current.SendGridKey, http.MethodGet, "/v3/user/webhooks/event/settings/"+url.PathEscape(events.WebhookID), nil, &hook); err != nil {
		return "", fmt.Errorf("the API key works, but the event webhook couldn't be read: %w", err)
	}
	if !hook.Enabled || hook.URL != events.URL {
		return "", fmt.Errorf("the API key works, but the event webhook is off or posts to %s; connect again to fix it", hook.URL)
	}

	return "The API key works and the event webhook posts to Tradehall.", nil
}

func disconnectSendGrid(ctx context.Context) (string, error) {
	current, err := Current(ctx)
	if err != nil {
		return "", err
	}
	if current.FromEnv {
		return "", integrations.ErrFromEnv
	}
	events, err := CurrentEvents(ctx)
	if err != nil {
		return "", err
	}

	note := ""
	if events.WebhookID != "" && current.SendGridKey != "" {
		if err := sendGridCall(ctx, current.SendGridKey, http.MethodDelete, "/v3/user/webhooks/event/settings/"+url.PathEscape(events.WebhookID), nil, nil); err != nil {
			note = " Delete the event webhook in SendGrid yourself: " + err.Error()
		}
	}
	if !events.FromEnv {
		if err := SaveEvents(ctx, ""); err != nil {
			return "", err
		}
	}

	if current.Mailer == SendGrid {
		current.Mailer = Log
	}
	current.SendGridKey = ""
	if err := Save(ctx, current); err != nil {
		return "", err
	}

	return "SendGrid is disconnected. Email is only logged until you choose SMTP under Settings > Email or connect again." + note, nil
}

// sendGridCall sends JSON to SendGrid's API and decodes its answer into out, when out isn't nil.
func sendGridCall(ctx context.Context, key, method, path string, body, out any) error {
	client := httpclient.Token(key).Timeout(20 * time.Second)
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		client = client.Body(data, "application/json")
	}
	res, err := client.Send(ctx, method, sendGridAPI+path)
	if err != nil {
		return fmt.Errorf("couldn't reach SendGrid: %w", err)
	}
	if res.Status == http.StatusForbidden || res.Status == http.StatusUnauthorized {
		return errors.New("the API key isn't allowed to change event webhooks; give it Mail Settings > Event Webhook access")
	}
	if !res.Successful() {
		return fmt.Errorf("SendGrid answered %d: %s", res.Status, sendGridMessage(res.Body, res.Text()))
	}
	if out == nil || len(res.Body) == 0 {
		return nil
	}

	return json.Unmarshal(res.Body, out)
}
