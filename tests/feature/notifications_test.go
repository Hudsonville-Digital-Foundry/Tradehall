package feature_test

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/notify"
	"tradehall/modules/notifications"
	"tradehall/tests"
)

// phone is a browser's push subscription: the keys a real browser keeps to read what Tradehall
// pushes, so the test can open each message the way the phone would.
type phone struct {
	key      *ecdh.PrivateKey
	auth     []byte
	endpoint string
}

func newPhone(t *testing.T, endpoint string) phone {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)

	return phone{key: key, auth: auth, endpoint: endpoint}
}

func (p phone) subscription(name string) map[string]any {
	b64 := base64.RawURLEncoding
	return map[string]any{
		"endpoint": p.endpoint,
		"keys":     map[string]string{"p256dh": b64.EncodeToString(p.key.PublicKey().Bytes()), "auth": b64.EncodeToString(p.auth)},
		"name":     name,
	}
}

type pushed struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// open decrypts an aes128gcm push body (RFC 8291) with the phone's keys.
func (p phone) open(t *testing.T, body []byte) pushed {
	t.Helper()
	salt, idLength := body[:16], int(body[20])
	serverKey := body[21 : 21+idLength]
	sealed := body[21+idLength:]

	server, err := ecdh.P256().NewPublicKey(serverKey)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := p.key.ECDH(server)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), p.key.PublicKey().Bytes()...), serverKey...)
	ikm, _ := hkdf.Key(sha256.New, shared, p.auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatalf("the push doesn't decrypt: %v", err)
	}
	if plain[len(plain)-1] != 0x02 {
		t.Fatalf("the push's last record has no 0x02 delimiter")
	}

	var message pushed
	if err := json.Unmarshal(plain[:len(plain)-1], &message); err != nil {
		t.Fatal(err)
	}

	return message
}

const applePush = "https://web.push.apple.com/QGuQyavXutnMH"

func fakePushService(c *laraveltest.Client, status int) *httpclienttest.Fake {
	return httpclienttest.New(c).PreventStrayRequests().
		Respond("web.push.apple.com/*", httpclienttest.Status(status))
}

func pushesTo(api *httpclienttest.Fake, endpoint string) []*httpclienttest.Request {
	sent := []*httpclienttest.Request{}
	for _, req := range api.Sent() {
		if req.URL == endpoint {
			sent = append(sent, req)
		}
	}
	return sent
}

func turnOnNotifications(t *testing.T, c *laraveltest.Client, user *models.User, p phone) {
	t.Helper()
	c.ActingAs(user).From("/settings/notifications").
		PostJSON("/settings/notifications/devices", p.subscription("iPhone (Home Screen app)")).
		AssertRedirect("/settings/notifications")
}

func TestStaffTurnOnNotificationsForADevice(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	p := newPhone(t, applePush)

	turnOnNotifications(t, c, owner, p)
	tests.Page(c.ActingAs(owner).Get("/settings/notifications").AssertOK(), "Notifications/Settings").
		AssertProp("devices.0.name", "iPhone (Home Screen app)")

	// Only real push services: anything else is a way to make Tradehall post somewhere.
	local := newPhone(t, "https://127.0.0.1/push")
	c.ActingAs(owner).From("/settings/notifications").
		PostJSON("/settings/notifications/devices", local.subscription("Laptop")).
		AssertInvalid("endpoint")

	contact := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(contact).PostJSON("/settings/notifications/devices", newPhone(t, applePush+"x").subscription("Phone")).
		AssertForbidden()
}

func TestAClientTicketNotifiesStaffPhones(t *testing.T) {
	c := tests.New(t)
	mailtest.New(c)
	api := fakePushService(c, http.StatusCreated)
	client := tests.Client(c)
	owner := tests.Owner(c)
	p := newPhone(t, applePush)
	turnOnNotifications(t, c, owner, p)

	// Someone who can't see tickets has a phone set up too, and hears nothing.
	other := tests.StaffWith(c, "invoicing.invoices.view")
	otherPhone := newPhone(t, applePush+"other")
	turnOnNotifications(t, c, other, otherPhone)

	c.ActingAs(tests.ContactOf(c, client)).Post("/portal/tickets", url.Values{
		"subject": {"Can't print"}, "body": {"The office printer shows an error."}, "priority": {"normal"},
	}).AssertRedirectContains("/portal/tickets/")

	sent := pushesTo(api, applePush)
	if len(sent) != 1 {
		t.Fatalf("sent %d pushes to the owner's phone, want 1", len(sent))
	}
	req := sent[0]
	if req.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(req.Header.Get("Authorization"), "vapid t=") {
		t.Errorf("the push went with headers %v", req.Header)
	}
	message := p.open(t, req.Body)
	if message.Title != client.Name || !strings.Contains(message.Body, "Can't print") || !strings.HasPrefix(message.URL, "/tickets/") {
		t.Errorf("the phone got %+v", message)
	}
	if len(pushesTo(api, applePush+"other")) != 0 {
		t.Error("someone without ticket access was notified")
	}
}

func TestPeopleChooseWhatNotifiesThem(t *testing.T) {
	c := tests.New(t)
	mailtest.New(c)
	api := fakePushService(c, http.StatusCreated)
	client := tests.Client(c)
	owner := tests.Owner(c)
	turnOnNotifications(t, c, owner, newPhone(t, applePush))

	c.ActingAs(owner).From("/settings/notifications").PutJSON("/settings/notifications", map[string]any{
		"kinds": map[string]bool{"support.ticket_opened": false}, "assigned_only": false,
	}).AssertRedirect("/settings/notifications")

	c.ActingAs(tests.ContactOf(c, client)).Post("/portal/tickets", url.Values{
		"subject": {"Printer"}, "body": {"Broken."}, "priority": {"normal"},
	}).AssertRedirectContains("/portal/tickets/")
	if sent := pushesTo(api, applePush); len(sent) != 0 {
		t.Fatalf("sent %d pushes for a kind the owner turned off", len(sent))
	}

	// Only clients assigned to me: another client's ticket stays quiet.
	c.ActingAs(owner).From("/settings/notifications").PutJSON("/settings/notifications", map[string]any{
		"kinds": map[string]bool{"support.ticket_opened": true}, "assigned_only": true,
	}).AssertRedirect("/settings/notifications")
	c.ActingAs(tests.ContactOf(c, client)).Post("/portal/tickets", url.Values{
		"subject": {"Printer again"}, "body": {"Still broken."}, "priority": {"normal"},
	}).AssertRedirectContains("/portal/tickets/")
	if sent := pushesTo(api, applePush); len(sent) != 0 {
		t.Fatalf("sent %d pushes about a client the owner isn't assigned to", len(sent))
	}
}

func TestADeviceThatUnsubscribedIsForgotten(t *testing.T) {
	c := tests.New(t)
	fakePushService(c, http.StatusGone)
	owner := tests.Owner(c)
	turnOnNotifications(t, c, owner, newPhone(t, applePush))

	if err := notify.Send(c.Context(), notify.Note{Kind: "notifications.message", Title: "Hi", Body: "There", Path: "/dashboard"}); err != nil {
		t.Fatal(err)
	}
	if count, _ := model.Query[notifications.Device]().Count(c.Context()); count != 0 {
		t.Errorf("%d devices left after the push service said the subscription is gone", count)
	}
}

func TestTheTestButtonAndTools(t *testing.T) {
	c := tests.New(t)
	api := fakePushService(c, http.StatusCreated)
	owner := tests.Owner(c)

	c.ActingAs(owner).From("/settings/notifications").Post("/settings/notifications/tests", url.Values{}).
		AssertInvalid("test")

	p := newPhone(t, applePush)
	turnOnNotifications(t, c, owner, p)
	c.ActingAs(owner).From("/settings/notifications").Post("/settings/notifications/tests", url.Values{}).
		AssertRedirect("/settings/notifications")
	if message := p.open(t, pushesTo(api, applePush)[0].Body); message.Title != "Notifications work" {
		t.Errorf("the test push was %+v", message)
	}

	useTool(t, c, owner, "notifications_update_settings", map[string]any{"kinds": map[string]bool{"invoicing.invoice_overdue": true}})
	settings := useTool(t, c, owner, "notifications_get_settings", map[string]any{})
	if !strings.Contains(settings, `"key":"invoicing.invoice_overdue","label":"An invoice reaches an overdue reminder","on":true`) {
		t.Errorf("settings after the update: %s", settings)
	}

	useTool(t, c, owner, "notifications_send", map[string]any{"title": "Acme", "body": "Call Todd back.", "path": "/clients"})
	sent := pushesTo(api, applePush)
	if message := p.open(t, sent[len(sent)-1].Body); message.Body != "Call Todd back." || message.URL != "/clients" {
		t.Errorf("notifications_send pushed %+v", message)
	}
}

func TestTheAppManifest(t *testing.T) {
	c := tests.New(t)

	c.Get("/manifest.webmanifest").AssertOK().
		AssertHeader("Content-Type", "application/manifest+json").
		AssertSee(`"display":"standalone"`).
		AssertSee(`"start_url":"/"`)
}

func useTool(t *testing.T, c *laraveltest.Client, user *models.User, name string, arguments map[string]any) string {
	t.Helper()
	result, err := callTool(c, user, name, arguments)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}
