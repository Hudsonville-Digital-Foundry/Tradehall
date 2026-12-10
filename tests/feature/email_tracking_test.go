package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"tradehall/core/mailers"
	"tradehall/mails"
	"tradehall/modules/invoicing"
	"tradehall/modules/support"
	"tradehall/tests"
)

// withSendGrid sends email through SendGrid's API with signed delivery events on.
func withSendGrid(t *testing.T) (*laraveltest.Client, sendGrid, *httpclienttest.Fake) {
	sg := newSendGrid(t)
	c := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER":                 "sendgrid",
		"SENDGRID_API_KEY":            "SG.key",
		"SENDGRID_WEBHOOK_PUBLIC_KEY": sg.public,
	}))
	fake := httpclienttest.New(c).Respond("api.sendgrid.com/v3/mail/send", httpclienttest.Status(202))

	return c, sg, fake
}

type sentPayload struct {
	CustomArgs       map[string]string `json:"custom_args"`
	TrackingSettings *struct {
		ClickTracking struct {
			Enable bool `json:"enable"`
		} `json:"click_tracking"`
		OpenTracking struct {
			Enable bool `json:"enable"`
		} `json:"open_tracking"`
	} `json:"tracking_settings"`
}

func payloads(t *testing.T, fake *httpclienttest.Fake) []sentPayload {
	t.Helper()
	var sent []sentPayload
	for _, req := range fake.Sent() {
		var p sentPayload
		if err := json.Unmarshal(req.Body, &p); err != nil {
			t.Fatal(err)
		}
		sent = append(sent, p)
	}

	return sent
}

func trackedOf(t *testing.T, c *laraveltest.Client, kind string, id int64) []mailers.TrackedEmail {
	t.Helper()
	found, err := mailers.EmailsFor(c.Context(), kind, id)
	if err != nil {
		t.Fatal(err)
	}

	return found[id]
}

func TestAnInvoiceEmailShowsWhenItWasOpenedAndClicked(t *testing.T) {
	c, sg, fake := withSendGrid(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).PutJSON("/settings/email/tracking", map[string]any{"opens": true, "clicks": true}).
		AssertRedirect("/settings/email")
	c.ActingAs(owner).Get("/settings/email").AssertOK().AssertInertia("Settings/Email")

	invoice := issue(t, c, tests.ClientWithOffice(c))
	sent := payloads(t, fake)
	if len(sent) != 1 || sent[0].TrackingSettings == nil || !sent[0].TrackingSettings.OpenTracking.Enable ||
		!sent[0].TrackingSettings.ClickTracking.Enable {
		t.Fatalf("SendGrid got %+v, want opens and clicks tracked", sent)
	}
	args := sent[0].CustomArgs
	if args["th_record"] != invoicing.TrackedInvoice || args["th_record_id"] != strconv.FormatInt(invoice.ID, 10) || args["th_message"] == "" {
		t.Fatalf("custom args %v", args)
	}

	emails := trackedOf(t, c, invoicing.TrackedInvoice, invoice.ID)
	if len(emails) != 1 || !emails[0].Tracked || emails[0].Status != mailers.Sent {
		t.Fatalf("tracked %+v", emails)
	}
	recipient := emails[0].Recipient
	message := args["th_message"]

	c.Travel(time.Minute)
	sg.post(t, c,
		sgEvent(c, recipient, "delivered", "th_message", message),
		map[string]any{"email": recipient, "event": "open", "timestamp": c.Now().Unix(), "th_message": message, "sg_machine_open": true},
	).AssertStatus(http.StatusNoContent)
	got := trackedOf(t, c, invoicing.TrackedInvoice, invoice.ID)[0]
	if got.Status != "delivered" || got.Opens != 1 || got.MachineOpens != 1 || got.OpenedAt == nil {
		t.Fatalf("after a machine open: %+v", got)
	}

	c.Travel(time.Hour)
	sg.post(t, c,
		sgEvent(c, recipient, "open", "th_message", message),
		sgEvent(c, recipient, "click", "th_message", message, "url", "https://portal.test/portal/invoices/1"),
		// Events for emails Tradehall doesn't follow are left alone.
		sgEvent(c, recipient, "open", "th_message", "someone-else"),
	).AssertStatus(http.StatusNoContent)
	got = trackedOf(t, c, invoicing.TrackedInvoice, invoice.ID)[0]
	if got.Opens != 2 || got.MachineOpens != 1 || got.Clicks != 1 || got.ClickedAt == nil ||
		got.LastURL == nil || *got.LastURL != "https://portal.test/portal/invoices/1" || !got.LastOpenedAt.After(*got.OpenedAt) {
		t.Fatalf("after a person opened and clicked: %+v", got)
	}

	page := tests.Page(c.ActingAs(owner).Get(fmt.Sprintf("/invoices/%d", invoice.ID)).AssertOK(), "Invoicing/Show")
	if page.Prop[float64]("emails.emails.0.clicks") != 1 || !page.Prop[bool]("emails.tracking.available") ||
		!page.Prop[bool]("emails.tracking.opens") {
		t.Errorf("page emails %v", page.Prop[map[string]any]("emails"))
	}

	call := caller(t, c)
	result := succeeded(t)(call(owner, "invoicing_get_invoice", map[string]any{"invoice_id": invoice.ID}))
	listed := result["emails"].(map[string]any)["emails"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["machine_opens"].(float64) != 1 {
		t.Errorf("tool emails %v", result["emails"])
	}
}

func TestTrackingIsOffUntilTurnedOnAndSignInEmailsNeverTrackClicks(t *testing.T) {
	c, _, fake := withSendGrid(t)

	invoice := issue(t, c, tests.ClientWithOffice(c))
	if sent := payloads(t, fake); len(sent) != 1 || sent[0].TrackingSettings == nil || sent[0].TrackingSettings.OpenTracking.Enable {
		t.Fatalf("SendGrid got %+v, want tracking explicitly off", sent)
	}
	if emails := trackedOf(t, c, invoicing.TrackedInvoice, invoice.ID); len(emails) != 1 || emails[0].Tracked {
		t.Fatalf("tracked %+v, want the email kept without tracking", emails)
	}

	call := caller(t, c)
	owner := tests.Owner(c)
	result := succeeded(t)(call(owner, "email_set_tracking", map[string]any{"opens": true, "clicks": true}))
	if tracking := result["tracking"].(map[string]any); !tracking["available"].(bool) || !tracking["clicks"].(bool) {
		t.Fatalf("tracking %v", result)
	}
	if got := succeeded(t)(call(owner, "email_get_tracking", nil)); !got["opens"].(bool) {
		t.Errorf("email_get_tracking %v", got)
	}
	if _, err := call(tests.StaffWith(c, "invoices.view"), "email_set_tracking", map[string]any{"opens": false, "clicks": false}); err == nil {
		t.Error("staff without the email permission changed tracking")
	}

	before := len(fake.Sent())
	if err := mail.To(mail.Addr("ada@example.com")).Send(c.Context(), mails.Invitation{Name: "Ada", Business: "Tradehall", InvitedBy: "Mike", URL: "https://tradehall.test/invite/x"}); err != nil {
		t.Fatal(err)
	}
	sent := payloads(t, fake)[before:]
	if len(sent) != 1 || sent[0].TrackingSettings == nil || sent[0].TrackingSettings.ClickTracking.Enable || sent[0].CustomArgs["th_message"] != "" {
		t.Errorf("sign-in email sent with %+v, want click tracking off and no tracking tags", sent)
	}
}

func TestTrackingNeedsSendGrid(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	tracking, err := mailers.CurrentTracking(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if tracking.Available || tracking.Reason == "" {
		t.Errorf("tracking %+v, want unavailable with the log mailer", tracking)
	}

	// Email about a record is still noted on it, so the page says when it went out.
	invoice := issue(t, c, tests.ClientWithOffice(c))
	if emails := trackedOf(t, c, invoicing.TrackedInvoice, invoice.ID); len(emails) != 1 || emails[0].Tracked {
		t.Fatalf("tracked %+v", emails)
	}
	page := tests.Page(c.ActingAs(owner).Get(fmt.Sprintf("/invoices/%d", invoice.ID)).AssertOK(), "Invoicing/Show")
	if page.Prop[bool]("emails.tracking.available") || page.Prop[string]("emails.emails.0.status") != mailers.Sent {
		t.Errorf("page emails %v", page.Prop[map[string]any]("emails"))
	}
}

func TestEmailedTicketRepliesShowTheirOpens(t *testing.T) {
	c, sg, fake := withSendGrid(t)
	owner := tests.Owner(c)
	if _, err := mailers.SaveTracking(c.Context(), mailers.TrackingSettings{Opens: true}); err != nil {
		t.Fatal(err)
	}
	_, contact, ticket := openTicket(t, c)
	reply, err := support.Reply(c.Context(), &ticket, owner, "Try turning it off and on.", false)
	if err != nil {
		t.Fatal(err)
	}

	var message string
	for _, p := range payloads(t, fake) {
		if p.CustomArgs["th_record"] == support.TrackedReply {
			message = p.CustomArgs["th_message"]
			if p.TrackingSettings.ClickTracking.Enable || !p.TrackingSettings.OpenTracking.Enable {
				t.Errorf("tracking %+v, want opens only", p.TrackingSettings)
			}
		}
	}
	if message == "" {
		t.Fatal("the staff reply's email wasn't tagged")
	}
	sg.post(t, c, sgEvent(c, contact.Email, "open", "th_message", message)).AssertStatus(http.StatusNoContent)

	page := tests.Page(c.ActingAs(owner).Get(fmt.Sprintf("/tickets/%d", ticket.ID)).AssertOK(), "Support/Show")
	key := fmt.Sprintf("reply_emails.%d.0.opens", reply.ID)
	if page.Prop[float64](key) != 1 {
		t.Errorf("reply emails %v", page.Prop[map[string]any]("reply_emails"))
	}
	if _, err := model.Query[mailers.TrackedEmail]().WhereEq("record_type", support.TrackedReply).First(c.Context()); err != nil {
		t.Error(err)
	}
}
