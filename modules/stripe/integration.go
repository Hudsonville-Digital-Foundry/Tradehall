package stripe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/httpclient"

	"tradehall/core/integrations"
	stored "tradehall/core/settings"
)

const connectionKey = "stripe.connection"

// webhookEvents are the events storeWebhook acts on.
var webhookEvents = []string{
	"invoice.paid", "invoice.voided", "invoice.payment_failed", "invoice.marked_uncollectible",
	"credit_note.created", "checkout.session.completed", "checkout.session.async_payment_succeeded",
	"payment_intent.succeeded",
}

// connection is the Stripe account Settings > Integrations connected.
type connection struct {
	SecretKey     string
	WebhookSecret string
	WebhookID     string
	Account       string
	Currency      string
	Tax           bool
}

// storedConnection is connection as saved, with the key and signing secret encrypted.
type storedConnection struct {
	SecretKey     string `json:"secret_key"`
	WebhookSecret string `json:"webhook_secret"`
	WebhookID     string `json:"webhook_id"`
	Account       string `json:"account"`
	Currency      string `json:"currency"`
	Tax           bool   `json:"tax"`
}

func savedConnection(ctx context.Context) (connection, error) {
	saved, ok, err := stored.Get[storedConnection](ctx, connectionKey)
	if err != nil || !ok {
		return connection{}, err
	}
	c := connection{WebhookID: saved.WebhookID, Account: saved.Account, Currency: saved.Currency, Tax: saved.Tax}
	if saved.SecretKey != "" {
		if c.SecretKey, err = crypt.DecryptString(ctx, saved.SecretKey); err != nil {
			return connection{}, fmt.Errorf("the saved secret key no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}
	if saved.WebhookSecret != "" {
		if c.WebhookSecret, err = crypt.DecryptString(ctx, saved.WebhookSecret); err != nil {
			return connection{}, fmt.Errorf("the saved webhook secret no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}

	return c, nil
}

func saveConnection(ctx context.Context, c connection) error {
	key, err := crypt.EncryptString(ctx, c.SecretKey)
	if err != nil {
		return err
	}
	secret, err := crypt.EncryptString(ctx, c.WebhookSecret)
	if err != nil {
		return err
	}

	return stored.Put(ctx, connectionKey, storedConnection{
		SecretKey: key, WebhookSecret: secret, WebhookID: c.WebhookID,
		Account: c.Account, Currency: c.Currency, Tax: c.Tax,
	})
}

func integration() integrations.Integration {
	return integrations.Integration{
		Key:     "stripe",
		Name:    "Stripe",
		Summary: "Stripe emails your invoices, collects card and bank payments, and keeps clients' cards for autopay.",
		Icon:    "credit-card",
		EnvVar:  "STRIPE_SECRET",
		Guide: []string{
			"In the Stripe Dashboard, open Developers > API keys and create a restricted key.",
			"Give it write access to Customers, Invoices, Invoice items, Credit notes, Checkout Sessions, Customer portal, Payment records, and Webhook endpoints, and read access to everything else it asks for. A secret key works too.",
			"Paste it here. Tradehall checks it and sets up the webhook that tells it when invoices are paid, so there's no signing secret to copy.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/stripe.md",
		Fields: []integrations.Field{
			{Key: "secret_key", Label: "Restricted or secret key", Kind: integrations.Secret, Placeholder: "rk_live_…", Hint: "Starts with rk_ or sk_. Use a test-mode key to try it first."},
			{Key: "currency", Label: "Currency", Kind: integrations.Text, Placeholder: "usd", Optional: true, Hint: "Three letters. Leave empty for US dollars."},
			{Key: "tax", Label: "Calculate sales tax with Stripe Tax", Kind: integrations.Checkbox, Optional: true, Hint: "Turn on Stripe Tax in the Dashboard first."},
		},
		Status:     stripeStatus,
		Connect:    connectStripe,
		Test:       testStripe,
		Disconnect: disconnectStripe,
	}
}

func webhookURL(ctx context.Context) string {
	return strings.TrimSuffix(config.From(ctx).App.URL, "/") + "/stripe/webhook"
}

func mode(key string) string {
	if strings.Contains(key, "_live_") {
		return "live"
	}

	return "test mode"
}

func stripeStatus(ctx context.Context) (integrations.Status, error) {
	current := settings(ctx)
	if env := servicesOf(ctx).env; env.SecretKey != "" {
		return integrations.Status{
			Connected: true, FromEnv: true, Account: "STRIPE_SECRET (" + mode(env.SecretKey) + ")",
			Facts: []integrations.Fact{
				{Label: "Webhook signing secret", Value: map[bool]string{true: "Set (STRIPE_WEBHOOK_SECRET)", false: "Not set"}[env.WebhookSecret != ""]},
				{Label: "Currency", Value: strings.ToUpper(env.Currency)},
			},
		}, nil
	}

	saved, err := savedConnection(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	status := integrations.Status{
		Connected: saved.SecretKey != "",
		Values:    integrations.Values{"currency": saved.Currency, "tax": map[bool]string{true: "true"}[saved.Tax]},
		Saved:     map[string]bool{"secret_key": saved.SecretKey != ""},
	}
	if status.Connected {
		status.Account = saved.Account + " (" + mode(saved.SecretKey) + ", key " + integrations.Hint(saved.SecretKey) + ")"
		status.Facts = []integrations.Fact{
			{Label: "Webhook", Value: webhookURL(ctx)},
			{Label: "Currency", Value: strings.ToUpper(current.Currency)},
			{Label: "Stripe Tax", Value: map[bool]string{true: "On", false: "Off"}[saved.Tax]},
		}
	}

	return status, nil
}

var currencyPattern = regexp.MustCompile(`^[a-z]{3}$`)

func connectStripe(ctx context.Context, values integrations.Values) (string, error) {
	if servicesOf(ctx).env.SecretKey != "" {
		return "", integrations.ErrFromEnv
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		return "", err
	}

	next := saved
	next.SecretKey = values.Get("secret_key")
	if next.SecretKey == "" {
		next.SecretKey = saved.SecretKey
	}
	switch {
	case next.SecretKey == "":
		return "", integrations.Refuse("secret_key", "Paste a restricted or secret key.")
	case strings.HasPrefix(next.SecretKey, "pk_"):
		return "", integrations.Refuse("secret_key", "That's a publishable key. Use a restricted key (rk_) or the secret key (sk_).")
	case !strings.HasPrefix(next.SecretKey, "rk_") && !strings.HasPrefix(next.SecretKey, "sk_"):
		return "", integrations.Refuse("secret_key", "Stripe keys start with rk_ or sk_.")
	}
	next.Currency = strings.ToLower(values.Get("currency"))
	if next.Currency != "" && !currencyPattern.MatchString(next.Currency) {
		return "", integrations.Refuse("currency", "Use the three-letter code, such as usd or cad.")
	}
	next.Tax = values.Bool("tax")

	if next.Account, err = accountName(ctx, next.SecretKey); err != nil {
		return "", err
	}

	target := webhookURL(ctx)
	kept := next.SecretKey == saved.SecretKey && saved.WebhookID != "" && webhookWorks(ctx, next.SecretKey, saved.WebhookID, target) == nil
	if !kept {
		if next.WebhookID, next.WebhookSecret, err = createWebhook(ctx, next.SecretKey, target); err != nil {
			return "", integrations.Refuse("secret_key", "The key works, but Tradehall couldn't set up the webhook, so nothing was saved: "+err.Error())
		}
	}
	if err := saveConnection(ctx, next); err != nil {
		return "", err
	}

	if kept {
		return "Stripe settings saved for " + next.Account + ".", nil
	}

	return fmt.Sprintf("Connected to %s (%s). The webhook is set up.", next.Account, mode(next.SecretKey)), nil
}

// accountName checks the key and names its account. A restricted key may not read the account,
// so a key that can list customers passes too.
func accountName(ctx context.Context, key string) (string, error) {
	account, err := keyed(ctx, key, http.MethodGet, "/account", nil)
	if err == nil {
		for _, name := range []string{account.String("settings", "dashboard", "display_name"), account.String("business_profile", "name"), account.String("id")} {
			if name != "" {
				return name, nil
			}
		}
	}
	var refused *Refused
	if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
		return "", integrations.Refuse("secret_key", "Stripe didn't accept the key, so nothing was saved: "+refused.Message)
	}
	if _, err := keyed(ctx, key, http.MethodGet, "/customers", url.Values{"limit": {"1"}}); err != nil {
		return "", integrations.Refuse("secret_key", "The key can't read customers, so nothing was saved: "+err.Error())
	}

	return "Stripe account", nil
}

// createWebhook replaces any endpoint already posting to target with one Tradehall made, and
// returns its ID and signing secret, which Stripe only shows when it's made.
func createWebhook(ctx context.Context, key, target string) (string, string, error) {
	existing, err := keyed(ctx, key, http.MethodGet, "/webhook_endpoints", url.Values{"limit": {"100"}})
	if err != nil {
		return "", "", err
	}
	data, _ := existing.Get("data").([]any)
	for _, item := range data {
		endpoint, _ := item.(map[string]any)
		if Object(endpoint).String("url") == target {
			if _, err := keyed(ctx, key, http.MethodDelete, "/webhook_endpoints/"+url.PathEscape(Object(endpoint).String("id")), nil); err != nil {
				return "", "", err
			}
		}
	}

	params := url.Values{"url": {target}, "description": {"Tradehall"}, "metadata[tradehall]": {"true"}}
	for _, event := range webhookEvents {
		params.Add("enabled_events[]", event)
	}
	created, err := keyed(ctx, key, http.MethodPost, "/webhook_endpoints", params)
	if err != nil {
		return "", "", err
	}
	if created.String("secret") == "" {
		return "", "", errors.New("Stripe didn't return the webhook's signing secret")
	}

	return created.String("id"), created.String("secret"), nil
}

func webhookWorks(ctx context.Context, key, id, target string) error {
	endpoint, err := keyed(ctx, key, http.MethodGet, "/webhook_endpoints/"+url.PathEscape(id), nil)
	if err != nil {
		return err
	}
	if endpoint.String("status") != "enabled" {
		return errors.New("the webhook is turned off in Stripe")
	}
	if endpoint.String("url") != target {
		return fmt.Errorf("the webhook posts to %s, not %s", endpoint.String("url"), target)
	}

	return nil
}

func testStripe(ctx context.Context, _ string) (string, error) {
	if env := servicesOf(ctx).env; env.SecretKey != "" {
		if _, err := accountName(ctx, env.SecretKey); err != nil {
			return "", err
		}
		return "The key in STRIPE_SECRET works.", nil
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		return "", err
	}
	if saved.SecretKey == "" {
		return "", errors.New("Stripe isn't connected")
	}
	if err := webhookWorks(ctx, saved.SecretKey, saved.WebhookID, webhookURL(ctx)); err != nil {
		return "", fmt.Errorf("%w; connect again to set it up", err)
	}

	return "The key works and the webhook is on.", nil
}

func disconnectStripe(ctx context.Context) (string, error) {
	if servicesOf(ctx).env.SecretKey != "" {
		return "", integrations.ErrFromEnv
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		return "", err
	}

	note := ""
	if saved.SecretKey != "" && saved.WebhookID != "" {
		if _, err := keyed(ctx, saved.SecretKey, http.MethodDelete, "/webhook_endpoints/"+url.PathEscape(saved.WebhookID), nil); err != nil {
			note = " Delete the webhook in the Stripe Dashboard yourself: " + err.Error()
		}
	}
	if err := stored.Forget(ctx, connectionKey); err != nil {
		return "", err
	}

	return "Stripe is disconnected. Clients can't pay online until you connect it again." + note, nil
}

// keyed calls Stripe with a key that isn't saved yet.
func keyed(ctx context.Context, key, method, path string, params url.Values) (Object, error) {
	c := httpclient.Token(key)
	target := base + path
	if method == http.MethodGet && params != nil {
		c = c.Query(params)
	} else if params != nil {
		c = c.Form(params)
	}
	response, err := c.Send(ctx, method, target)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach Stripe: %w", err)
	}

	return read(response)
}
