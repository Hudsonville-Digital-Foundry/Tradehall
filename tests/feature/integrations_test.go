package feature_test

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/integrations"
	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/stripe"
	"tradehall/modules/support"
	"tradehall/tests"
)

func connectIntegration(c *laraveltest.Client, user *models.User, key string, values map[string]string) *webtest.Response {
	return c.ActingAs(user).From("/settings/integrations").PutJSON("/settings/integrations/"+key, map[string]any{"values": values})
}

// card is the prop path of the integration's card on the page, or "".
func card(page *webtest.Response, key string) string {
	for i := range 10 {
		path := "integrations." + strconv.Itoa(i)
		if page.Prop[string](path+".key") == key {
			return path
		}
	}
	return ""
}

func lastLog(t *testing.T, c *laraveltest.Client, key string) integrations.Entry {
	t.Helper()
	entry, err := model.Query[integrations.Entry]().WhereEq("integration", key).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatalf("no log entry for %s: %v", key, err)
	}
	return entry
}

func TestTheIntegrationsPageListsACardPerService(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	page := c.ActingAs(owner).Get("/settings/integrations").AssertOK()
	tests.Page(page, "Settings/Integrations")
	for _, key := range []string{"sendgrid", "stripe", "twilio", "anthropic"} {
		if card(page, key) == "" {
			t.Errorf("no %s card", key)
		}
	}

	c.ActingAs(tests.StaffWith(c, "support.texts.manage")).Get("/settings/integrations").AssertForbidden()
	c.ActingAs(tests.StaffWith(c, "system.integrations")).Get("/settings/integrations").AssertOK()
	c.ActingAs(tests.StaffWith(c, "system.integrations")).PutJSON("/settings/integrations/twilio", map[string]any{"values": map[string]string{}}).AssertNotFound()
}

func TestConnectingStripeSetsUpTheWebhookAndKeepsTheKeySecret(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	target := webhookURL(c, "/stripe/webhook")
	api := httpclienttest.New(c).PreventStrayRequests().
		Respond("api.stripe.com/v1/account", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("Authorization") != "Bearer rk_test_good" {
				return httpclienttest.JSON(map[string]any{"error": map[string]string{"message": "Invalid API Key provided"}}).WithStatus(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"id": "acct_1", "settings": map[string]any{"dashboard": map[string]string{"display_name": "Hudsonville Digital"}}})
		})).
		Respond("api.stripe.com/v1/webhook_endpoints/we_old", httpclienttest.JSON(map[string]any{"id": "we_old", "deleted": true})).
		Respond("api.stripe.com/v1/webhook_endpoints/we_new", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Method == http.MethodDelete {
				return httpclienttest.JSON(map[string]any{"id": "we_new", "deleted": true})
			}
			return httpclienttest.JSON(map[string]any{"id": "we_new", "status": "enabled", "url": target})
		})).
		Respond("api.stripe.com/v1/webhook_endpoints*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Method == http.MethodGet {
				return httpclienttest.JSON(map[string]any{"data": []any{
					map[string]any{"id": "we_old", "url": target},
					map[string]any{"id": "we_other", "url": "https://elsewhere.example/hook"},
				}})
			}
			return httpclienttest.JSON(map[string]any{"id": "we_new", "secret": "whsec_new", "status": "enabled", "url": target})
		}))

	connectIntegration(c, owner, "stripe", map[string]string{"secret_key": "pk_test_1"}).AssertInvalid("stripe.secret_key")
	connectIntegration(c, owner, "stripe", map[string]string{"secret_key": "rk_test_bad"}).AssertInvalid("stripe.secret_key")
	if entry := lastLog(t, c, "stripe"); entry.OK || entry.UserID == nil || *entry.UserID != owner.ID {
		t.Errorf("log %+v, want the failed attempt logged against the owner", entry)
	}

	connectIntegration(c, owner, "stripe", map[string]string{"secret_key": "rk_test_good", "currency": "CAD", "tax": "true"}).AssertRedirect("/settings/integrations")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodDelete && strings.HasSuffix(req.URL, "/webhook_endpoints/we_old")
	})
	api.AssertNotSent(func(req *httpclienttest.Request) bool { return strings.HasSuffix(req.URL, "/we_other") })
	api.AssertSent(func(req *httpclienttest.Request) bool {
		form, _ := url.ParseQuery(string(req.Body))
		return req.Method == http.MethodPost && strings.HasSuffix(req.URL, "/webhook_endpoints") &&
			form.Get("url") == target && len(form["enabled_events[]"]) > 0
	})

	saved, _, _ := settings.Get[map[string]any](c.Context(), "stripe.connection")
	if saved["secret_key"] == "rk_test_good" || saved["webhook_secret"] == "whsec_new" || saved["currency"] != "cad" {
		t.Errorf("saved %v, want the key and secret encrypted", saved)
	}
	page := c.ActingAs(owner).Get("/settings/integrations")
	page.AssertDontSee("rk_test_good").AssertDontSee("whsec_new")
	if account := page.Prop[string](card(page, "stripe") + ".status.account"); !strings.Contains(account, "Hudsonville Digital") {
		t.Errorf("account %q", account)
	}

	// The webhook Stripe made is signed with the secret Tradehall saved.
	payload, _ := json.Marshal(map[string]any{"type": "customer.created", "data": map[string]any{"object": map[string]any{}}})
	c.WithHeader("Stripe-Signature", stripe.Sign(payload, "whsec_new", c.Now().Unix())).
		PostBody("/stripe/webhook", "application/json", payload).AssertOK()

	c.ActingAs(owner).From("/settings/integrations").Post("/settings/integrations/stripe/test", url.Values{}).AssertRedirect("/settings/integrations")
	if entry := lastLog(t, c, "stripe"); !entry.OK || entry.Action != integrations.Tested {
		t.Errorf("log %+v", entry)
	}

	c.ActingAs(owner).Delete("/settings/integrations/stripe").AssertRedirect("/settings/integrations")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodDelete && strings.HasSuffix(req.URL, "/webhook_endpoints/we_new")
	})
	if _, ok, _ := settings.Get[map[string]any](c.Context(), "stripe.connection"); ok {
		t.Error("disconnecting should forget the key")
	}
}

func TestTheEnvironmentLocksACard(t *testing.T) {
	c := tests.New(t, withStripe)
	owner := tests.Owner(c)
	httpclienttest.New(c).PreventStrayRequests()

	page := c.ActingAs(owner).Get("/settings/integrations")
	if !page.Prop[bool](card(page, "stripe") + ".status.from_env") {
		t.Error("STRIPE_SECRET should lock the Stripe card")
	}
	connectIntegration(c, owner, "stripe", map[string]string{"secret_key": "rk_test_good"}).AssertInvalid("stripe")
	c.ActingAs(owner).Delete("/settings/integrations/stripe").AssertInvalid("stripe")
}

// fakeTwilioAccount answers the account, number lookup, and number update calls a Twilio connect
// makes, keeping the number's webhook.
func fakeTwilioAccount(c *laraveltest.Client) (*httpclienttest.Fake, *string) {
	smsURL := ""
	auth := func(req *httpclienttest.Request) bool {
		user, password, _ := basicAuth(req)
		return user == twilioSID && password == twilioToken
	}
	fake := httpclienttest.New(c).PreventStrayRequests().
		Respond("api.twilio.com/2010-04-01/Accounts/*/IncomingPhoneNumbers/PN1.json", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			form, _ := url.ParseQuery(string(req.Body))
			smsURL = form.Get("SmsUrl")
			return httpclienttest.JSON(map[string]any{"sid": "PN1", "sms_url": smsURL})
		})).
		Respond("api.twilio.com/2010-04-01/Accounts/*/IncomingPhoneNumbers.json*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if !strings.Contains(req.URL, url.QueryEscape(twilioFrom)) {
				return httpclienttest.JSON(map[string]any{"incoming_phone_numbers": []any{}})
			}
			return httpclienttest.JSON(map[string]any{"incoming_phone_numbers": []any{map[string]any{"sid": "PN1", "sms_url": smsURL}}})
		})).
		Respond("api.twilio.com/2010-04-01/Accounts/*/Messages.json", httpclienttest.JSON(map[string]any{"sid": "SM1", "status": "queued"})).
		Respond("api.twilio.com/2010-04-01/Accounts/*.json", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if !auth(req) {
				return httpclienttest.JSON(map[string]any{"code": 20003, "message": "Authenticate"}).WithStatus(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"sid": twilioSID, "status": "active"})
		}))

	return fake, &smsURL
}

func TestConnectingTwilioPointsTheNumberAtTradehall(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	fake, smsURL := fakeTwilioAccount(c)

	connectIntegration(c, owner, "twilio", map[string]string{"account_sid": twilioSID, "auth_token": "wrong", "from": "616-555-0100"}).AssertInvalid("twilio.account_sid")
	connectIntegration(c, owner, "twilio", map[string]string{"account_sid": twilioSID, "auth_token": twilioToken, "from": "616-555-0199"}).AssertInvalid("twilio.from")
	connectIntegration(c, owner, "twilio", map[string]string{"account_sid": twilioSID, "auth_token": twilioToken, "from": "616-555-0100"}).AssertRedirect("/settings/integrations")

	if *smsURL != webhookURL(c, "/support/twilio/sms") {
		t.Errorf("the number's webhook is %q", *smsURL)
	}
	saved, _, _ := settings.Get[map[string]string](c.Context(), "support.texts")
	if saved["from"] != twilioFrom || saved["auth_token"] == "" || saved["auth_token"] == twilioToken {
		t.Errorf("saved %v, want the number in E.164 and the token encrypted", saved)
	}
	c.ActingAs(owner).Get("/settings/integrations").AssertDontSee(twilioToken)

	// Leaving the token empty keeps it.
	connectIntegration(c, owner, "twilio", map[string]string{"account_sid": twilioSID, "auth_token": "", "from": "(616) 555-0100"}).AssertRedirect("/settings/integrations")
	if current, _ := support.CurrentTextSettings(c.Context()); current.AuthToken != twilioToken {
		t.Errorf("settings %+v", current)
	}

	// Test checks the webhook and, given a phone, texts it.
	c.ActingAs(owner).From("/settings/integrations").PostJSON("/settings/integrations/twilio/test", map[string]string{"input": "616 555 0144"}).AssertRedirect("/settings/integrations")
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		form, _ := url.ParseQuery(string(req.Body))
		return strings.HasSuffix(req.URL, "/Messages.json") && form.Get("To") == "+16165550144"
	})

	c.ActingAs(owner).Delete("/settings/integrations/twilio").AssertRedirect("/settings/integrations")
	if *smsURL != "" {
		t.Errorf("disconnecting should clear the number's webhook, it's %q", *smsURL)
	}
	if current, _ := support.CurrentTextSettings(c.Context()); current.Ready() {
		t.Error("disconnecting should forget the account")
	}
}

func TestTheOldTextSettingsPageMovedToIntegrations(t *testing.T) {
	c := tests.New(t)
	c.ActingAs(tests.Owner(c)).WithoutRedirects().Get("/settings/texts").AssertRedirect("/settings/integrations#twilio")
}

func TestConnectingSendGridTurnsOnSignedDeliveryEvents(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": ""}))
	owner := tests.Owner(c)
	sg := newSendGrid(t)
	target := webhookURL(c, mailers.EventsPath)
	api := httpclienttest.New(c).PreventStrayRequests().
		Respond("api.sendgrid.com/v3/scopes", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("Authorization") != "Bearer SG.good" {
				return httpclienttest.Status(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"scopes": []string{"mail.send", "user.webhooks.event.settings.create"}})
		})).
		Respond("api.sendgrid.com/v3/user/webhooks/event/settings/all", httpclienttest.JSON(map[string]any{"max_allowed": 5, "webhooks": []any{}})).
		Respond("api.sendgrid.com/v3/user/webhooks/event/settings/signed/wh_1", httpclienttest.JSON(map[string]any{"id": "wh_1", "public_key": sg.public})).
		Respond("api.sendgrid.com/v3/user/webhooks/event/settings/wh_1", httpclienttest.JSON(map[string]any{"id": "wh_1", "enabled": true, "url": target})).
		Respond("api.sendgrid.com/v3/user/webhooks/event/settings", httpclienttest.JSON(map[string]any{"id": "wh_1", "enabled": true, "url": target}).WithStatus(http.StatusCreated))

	connectIntegration(c, owner, "sendgrid", map[string]string{"api_key": "SG.bad"}).AssertInvalid("sendgrid.api_key")
	connectIntegration(c, owner, "sendgrid", map[string]string{"api_key": "SG.good"}).AssertRedirect("/settings/integrations")

	api.AssertSent(func(req *httpclienttest.Request) bool {
		body, _ := req.JSON[map[string]any]()
		return req.Method == http.MethodPost && strings.HasSuffix(req.URL, "/event/settings") && body["url"] == target && body["bounce"] == true
	})
	current, _ := mailers.Current(c.Context())
	if current.Mailer != mailers.SendGrid || current.SendGridKey != "SG.good" {
		t.Errorf("mailer %+v, want SendGrid with the key", current)
	}
	// Events signed with the key SendGrid returned are now taken.
	sg.post(t, c, sgEvent(c, "todd@craft.test", "delivered")).AssertStatus(http.StatusNoContent)
	if !c.ActingAs(owner).Get("/settings/email").Prop[bool]("events_on") {
		t.Error("the email page should say delivery events are on")
	}

	c.ActingAs(owner).From("/settings/integrations").Post("/settings/integrations/sendgrid/test", url.Values{}).AssertRedirect("/settings/integrations")
	if entry := lastLog(t, c, "sendgrid"); !entry.OK {
		t.Errorf("test %+v", entry)
	}

	c.ActingAs(owner).Delete("/settings/integrations/sendgrid").AssertRedirect("/settings/integrations")
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodDelete && strings.HasSuffix(req.URL, "/event/settings/wh_1")
	})
	if current, _ := mailers.Current(c.Context()); current.Mailer != mailers.Log || current.HasSendGridKey {
		t.Errorf("mailer %+v, want logging with no key", current)
	}
	sg.post(t, c, sgEvent(c, "todd@craft.test", "delivered")).AssertStatus(http.StatusNotFound)
}

func TestTheEmailPageNeedsSendGridConnectedFirst(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": ""}))
	c.ActingAs(tests.Owner(c)).PutJSON("/settings/email", map[string]any{"mailer": "sendgrid", "from_address": "hello@acme.test"}).AssertInvalid("mailer")
}

func TestConnectingClaudeChecksTheKey(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	httpclienttest.New(c).PreventStrayRequests().
		Respond("api.anthropic.com/v1/models*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("x-api-key") != "sk-ant-good" {
				return httpclienttest.JSON(map[string]any{"error": map[string]string{"message": "invalid x-api-key"}}).WithStatus(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"data": []any{}})
		}))

	if c.ActingAs(owner).Get("/agents").Prop[bool]("configured") {
		t.Fatal("agents should be off before Claude is connected")
	}
	connectIntegration(c, owner, "anthropic", map[string]string{"api_key": "sk-ant-bad"}).AssertInvalid("anthropic.api_key")
	connectIntegration(c, owner, "anthropic", map[string]string{"api_key": "sk-ant-good"}).AssertRedirect("/settings/integrations")
	if !c.ActingAs(owner).Get("/agents").Prop[bool]("configured") {
		t.Error("agents should run once Claude is connected")
	}
	saved, _, _ := settings.Get[map[string]string](c.Context(), "agents.anthropic")
	if saved["api_key"] == "" || saved["api_key"] == "sk-ant-good" {
		t.Errorf("saved %v, want the key encrypted", saved)
	}

	c.ActingAs(owner).Delete("/settings/integrations/anthropic").AssertRedirect("/settings/integrations")
	if c.ActingAs(owner).Get("/agents").Prop[bool]("configured") {
		t.Error("disconnecting should turn agents off")
	}
}

func TestReencryptMovesSecretsToTheNewKey(t *testing.T) {
	old := crypt.GenerateKey(crypt.AES256CBC)
	c := tests.New(t, laraveltest.Env(map[string]string{"APP_PREVIOUS_KEYS": old}))
	oldEncrypter, err := crypt.New(old, crypt.AES256CBC)
	if err != nil {
		t.Fatal(err)
	}

	value, _ := json.Marshal(map[string]any{"api_key": oldEncrypter.EncryptString("sk-ant-old"), "note": "plain"})
	if err := model.Create(c.Context(), &models.Setting{Key: "agents.anthropic", Value: db.NewJSON(jsontext.Value(value))}); err != nil {
		t.Fatal(err)
	}
	owner := tests.Owner(c)
	if _, err := db.Table("users").WhereEq("id", owner.ID).Update(c.Context(), db.Values{"two_factor_secret": oldEncrypter.EncryptString("TOTPSECRET")}); err != nil {
		t.Fatal(err)
	}

	c.Command("secrets:reencrypt").AssertSuccessful().AssertErrorOutputContains("Settings: re-encrypted 1.").AssertErrorOutputContains("users.two_factor_secret: re-encrypted 1.")

	current, _ := crypt.From(c.Context())
	only, _ := crypt.New("base64:"+base64.StdEncoding.EncodeToString(current.Keys()[0]), crypt.AES256CBC)
	saved, _, _ := settings.Get[map[string]string](c.Context(), "agents.anthropic")
	if key, err := only.DecryptString(saved["api_key"]); err != nil || key != "sk-ant-old" || saved["note"] != "plain" {
		t.Errorf("setting %v didn't move to the current key: %v", saved, err)
	}
	secret, _ := db.Table("users").WhereEq("id", owner.ID).Pluck[string](c.Context(), "two_factor_secret")
	if plain, err := only.DecryptString(secret[0]); err != nil || plain != "TOTPSECRET" {
		t.Errorf("two-factor secret didn't move: %v", err)
	}

	// A second run finds nothing left.
	c.Command("secrets:reencrypt").AssertErrorOutputContains("Settings: re-encrypted 0.")
}
