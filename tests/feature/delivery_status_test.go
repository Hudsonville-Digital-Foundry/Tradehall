package feature_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"tradehall/actions"
	"tradehall/core/deliveries"
	"tradehall/core/models"
	"tradehall/modules/support"
	"tradehall/tests"
)

// sendGrid signs event webhooks the way SendGrid does.
type sendGrid struct {
	key    *ecdsa.PrivateKey
	public string
}

func newSendGrid(t *testing.T) sendGrid {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return sendGrid{key: key, public: base64.StdEncoding.EncodeToString(der)}
}

func (s sendGrid) post(t *testing.T, c *laraveltest.Client, events ...map[string]any) *webtest.Response {
	t.Helper()
	body, _ := json.Marshal(events)
	timestamp := strconv.FormatInt(c.Now().Unix(), 10)
	digest := sha256.Sum256(append([]byte(timestamp), body...))
	sig, err := ecdsa.SignASN1(rand.Reader, s.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return c.WithHeader("X-Twilio-Email-Event-Webhook-Signature", base64.StdEncoding.EncodeToString(sig)).
		WithHeader("X-Twilio-Email-Event-Webhook-Timestamp", timestamp).
		PostBody("/email/sendgrid/events", "application/json", body)
}

func withSendGridEvents(t *testing.T) (*laraveltest.Client, sendGrid) {
	sg := newSendGrid(t)
	return tests.New(t, laraveltest.Env(map[string]string{"SENDGRID_WEBHOOK_PUBLIC_KEY": sg.public})), sg
}

func contactWith(t *testing.T, c *laraveltest.Client, email, phone string) (*models.Client, models.ClientContact) {
	t.Helper()
	client := tests.Client(c)
	contact := models.ClientContact{ClientID: client.ID, Name: "Todd Baker", Email: &email, Phone: &phone}
	if err := actions.SaveContact(c.Context(), &contact, false, tests.Owner(c)); err != nil {
		t.Fatal(err)
	}
	return client, contact
}

func sgEvent(c *laraveltest.Client, email, kind string, extra ...string) map[string]any {
	e := map[string]any{"email": email, "event": kind, "timestamp": c.Now().Unix()}
	for i := 0; i+1 < len(extra); i += 2 {
		e[extra[i]] = extra[i+1]
	}
	return e
}

func TestSendGridEventsShowOnTheContact(t *testing.T) {
	c, sg := withSendGridEvents(t)
	client, _ := contactWith(t, c, "Todd@Craft.test", "616-555-0123")

	sg.post(t, c, sgEvent(c, "todd@craft.test", "processed"), sgEvent(c, "todd@craft.test", "delivered")).AssertStatus(http.StatusNoContent)
	page := c.ActingAs(tests.Owner(c)).Get("/clients/" + strconv.FormatInt(client.ID, 10)).AssertOK()
	if page.Prop[string]("contacts.0.email_status.last_status") != deliveries.Delivered ||
		!page.Prop[bool]("contacts.0.email_status.subscribed") {
		t.Fatalf("email status %v, want delivered and subscribed", page.Prop[map[string]any]("contacts.0.email_status"))
	}

	c.Travel(time.Minute)
	sg.post(t, c, sgEvent(c, "todd@craft.test", "bounce", "type", "bounce", "reason", "550 5.1.1 mailbox does not exist"))
	page = c.ActingAs(tests.Owner(c)).Get("/clients/" + strconv.FormatInt(client.ID, 10))
	if page.Prop[bool]("contacts.0.email_status.subscribed") || page.Prop[string]("contacts.0.email_status.reason") != "bounced" ||
		page.Prop[string]("contacts.0.email_status.last_detail") != "550 5.1.1 mailbox does not exist" {
		t.Errorf("email status %v, want a hard bounce", page.Prop[map[string]any]("contacts.0.email_status"))
	}
}

func TestUnsubscribesAndResubscribes(t *testing.T) {
	c, sg := withSendGridEvents(t)
	contactWith(t, c, "todd@craft.test", "")
	status := func() deliveries.Status {
		found, err := deliveries.For(c.Context(), deliveries.Email, "todd@craft.test")
		if err != nil {
			t.Fatal(err)
		}
		return found["todd@craft.test"]
	}

	sg.post(t, c, sgEvent(c, "todd@craft.test", "group_unsubscribe"))
	if s := status(); s.Subscribed || s.Reason == nil || *s.Reason != "unsubscribed" {
		t.Errorf("status %+v, want unsubscribed", s)
	}
	sg.post(t, c, sgEvent(c, "todd@craft.test", "group_resubscribe"))
	if !status().Subscribed {
		t.Error("a resubscribe should turn email back on")
	}
	sg.post(t, c, sgEvent(c, "todd@craft.test", "spamreport"))
	if s := status(); s.Subscribed || *s.Reason != "reported spam" {
		t.Errorf("status %+v, want reported spam", s)
	}
	sg.post(t, c, sgEvent(c, "todd@craft.test", "dropped", "reason", "Spam Reporting Address"))
	if s := status(); s.LastStatus == nil || *s.LastStatus != deliveries.Dropped {
		t.Errorf("status %+v, want the drop kept", s)
	}
	// A soft block isn't an unsubscribe.
	c2, sg2 := withSendGridEvents(t)
	sg2.post(t, c2, sgEvent(c2, "front@riverbend.test", "bounce", "type", "blocked", "reason", "IP listed"))
	found, _ := deliveries.For(c2.Context(), deliveries.Email, "front@riverbend.test")
	if s := found["front@riverbend.test"]; !s.Subscribed || *s.LastStatus != deliveries.Blocked {
		t.Errorf("status %+v, want blocked and still subscribed", s)
	}
}

func TestAnOlderEventDoesntReplaceANewerOne(t *testing.T) {
	c, sg := withSendGridEvents(t)
	late := sgEvent(c, "todd@craft.test", "deferred", "response", "try later")
	c.Travel(2 * time.Minute)
	sg.post(t, c, sgEvent(c, "todd@craft.test", "delivered"), late)
	found, _ := deliveries.For(c.Context(), deliveries.Email, "todd@craft.test")
	if s := found["todd@craft.test"]; s.LastStatus == nil || *s.LastStatus != deliveries.Delivered {
		t.Errorf("status %+v, want delivered to stand", s)
	}
}

func TestTheEventWebhookChecksTheSignature(t *testing.T) {
	c, _ := withSendGridEvents(t)
	forger := newSendGrid(t)
	forger.post(t, c, sgEvent(c, "todd@craft.test", "unsubscribe")).AssertStatus(http.StatusForbidden)
	c.PostBody("/email/sendgrid/events", "application/json", []byte("[]")).AssertStatus(http.StatusForbidden)

	off := tests.New(t)
	newSendGrid(t).post(t, off, sgEvent(off, "todd@craft.test", "unsubscribe")).AssertStatus(http.StatusNotFound)
}

func TestTheKeyCanBeSavedOnTheEmailPage(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	sg := newSendGrid(t)

	c.ActingAs(owner).PutJSON("/settings/email/events", map[string]string{"public_key": "not a key"}).AssertInvalid("public_key")
	c.ActingAs(owner).PutJSON("/settings/email/events", map[string]string{"public_key": sg.public}).AssertValid()
	if !c.ActingAs(owner).Get("/settings/email").Prop[bool]("events.on") {
		t.Fatal("the page should say events are on")
	}
	sg.post(t, c, sgEvent(c, "todd@craft.test", "delivered")).AssertStatus(http.StatusNoContent)

	staff := tests.StaffWith(c)
	c.ActingAs(staff).PutJSON("/settings/email/events", map[string]string{"public_key": ""}).AssertForbidden()
}

func TestTextStatusesAndStopShowOnTheContact(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	client, _ := contactWith(t, c, "todd@craft.test", "(616) 555-0123")
	path := "/clients/" + strconv.FormatInt(client.ID, 10)

	form := url.Values{"MessageSid": {"SMcode"}, "MessageStatus": {"undelivered"}, "ErrorCode": {"30034"}, "To": {"+16165550123"}, "AccountSid": {twilioSID}}
	c.WithHeader("X-Twilio-Signature", support.TwilioSignature(twilioToken, webhookURL(c, "/support/twilio/status"), form)).Post("/support/twilio/status", form).AssertStatus(http.StatusNoContent)
	page := c.ActingAs(tests.Owner(c)).Get(path)
	if page.Prop[string]("contacts.0.text_status.last_status") != "undelivered" {
		t.Fatalf("text status %v, want undelivered", page.Prop[map[string]any]("contacts.0.text_status"))
	}

	postText(c, "+16165550123", "STOP")
	page = c.ActingAs(tests.Owner(c)).Get(path)
	if page.Prop[bool]("contacts.0.text_status.subscribed") || page.Prop[string]("contacts.0.text_status.reason") != "replied STOP" {
		t.Errorf("text status %v, want opted out", page.Prop[map[string]any]("contacts.0.text_status"))
	}
	postText(c, "+16165550123", "START")
	if !c.ActingAs(tests.Owner(c)).Get(path).Prop[bool]("contacts.0.text_status.subscribed") {
		t.Error("START should turn texts back on")
	}
}
