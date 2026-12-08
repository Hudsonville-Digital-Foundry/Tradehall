package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/actions"
	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/support"
	"tradehall/tests"
)

const (
	twilioSID   = "AC00000000000000000000000000000001"
	twilioToken = "twilio-test-token"
	twilioFrom  = "+16165550100"
)

func withTwilio(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{
		"TWILIO_ACCOUNT_SID": twilioSID,
		"TWILIO_AUTH_TOKEN":  twilioToken,
		"TWILIO_FROM":        "(616) 555-0100",
	}))
}

// fakeTwilio answers Twilio's API and keeps each text Tradehall sent.
type fakeTwilio struct {
	mu     sync.Mutex
	sent   []url.Values
	refuse *httpclienttest.Response
	api    *httpclienttest.Fake
}

func newFakeTwilio(c *laraveltest.Client) *fakeTwilio {
	f := &fakeTwilio{}
	f.api = httpclienttest.New(c).PreventStrayRequests().
		Respond("api.twilio.com/2010-04-01/Accounts/*/Messages.json", httpclienttest.AnswerFunc(f.message)).
		Respond("api.twilio.com/2010-04-01/Accounts/*/Messages/*/Media/*", httpclienttest.Text("\xff\xd8\xff photo bytes").WithHeader("Content-Type", "image/jpeg")).
		Respond("api.twilio.com/2010-04-01/Accounts/*.json", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if user, password, _ := basicAuth(req); user != twilioSID || password != twilioToken {
				return httpclienttest.JSON(map[string]any{"code": 20003, "message": "Authenticate"}).WithStatus(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"sid": twilioSID, "status": "active"})
		}))

	return f
}

func basicAuth(req *httpclienttest.Request) (string, string, bool) {
	r := http.Request{Header: req.Header}
	return r.BasicAuth()
}

func (f *fakeTwilio) message(req *httpclienttest.Request) httpclienttest.Answer {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil {
		return *f.refuse
	}
	form, _ := url.ParseQuery(string(req.Body))
	f.sent = append(f.sent, form)

	return httpclienttest.JSON(map[string]any{"sid": fmt.Sprintf("SM%032d", len(f.sent)), "status": "queued"}).WithStatus(http.StatusCreated)
}

func (f *fakeTwilio) texts() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.sent...)
}

// webhookURL is the address Settings > Text messages tells the owner to give Twilio.
func webhookURL(c *laraveltest.Client, path string) string {
	return strings.TrimSuffix(config.From(c.Context()).App.URL, "/") + path
}

var smsCounter int

// postText posts an incoming text to the webhook, signed as Twilio signs it.
func postText(c *laraveltest.Client, from, body string, extra ...string) *laraveltest.Client {
	smsCounter++
	form := url.Values{
		"MessageSid": {fmt.Sprintf("SMin%030d", smsCounter)},
		"AccountSid": {twilioSID},
		"From":       {from},
		"To":         {twilioFrom},
		"Body":       {body},
		"NumMedia":   {"0"},
	}
	for i := 0; i+1 < len(extra); i += 2 {
		form.Set(extra[i], extra[i+1])
	}
	signature := support.TwilioSignature(twilioToken, webhookURL(c, "/support/twilio/sms"), form)
	c.WithHeader("X-Twilio-Signature", signature).Post("/support/twilio/sms", form).AssertOK()

	return c
}

func lastText(t *testing.T, c *laraveltest.Client, direction support.Direction) support.TextMessage {
	t.Helper()
	text, err := model.Query[support.TextMessage]().WhereEq("direction", direction).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// textingContact is a contact with a phone and no portal login, as most people who text are.
func textingContact(t *testing.T, c *laraveltest.Client, client *models.Client, name, phone string) models.ClientContact {
	t.Helper()
	contact := models.ClientContact{ClientID: client.ID, Name: name, Phone: &phone}
	if err := actions.SaveContact(c.Context(), &contact, false, tests.Owner(c)); err != nil {
		t.Fatal(err)
	}
	return contact
}

func TestAContactsTextOpensATicketAndTheyHearBackByText(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	client := tests.Client(c)
	contact := textingContact(t, c, client, "Todd Baker", "616.555.0123")

	postText(c, "+16165550123", "The front desk printer won't print\nIt says offline.")

	in := lastText(t, c, support.Incoming)
	if in.Outcome != support.Opened || in.TicketID == nil || in.ContactID == nil || *in.ContactID != contact.ID {
		t.Fatalf("text %+v, want a ticket opened for the contact", in)
	}
	ticket, err := model.Find[support.Ticket](c.Context(), *in.TicketID)
	if err != nil {
		t.Fatal(err)
	}
	if ticket.ClientID != client.ID || ticket.Subject != "The front desk printer won't print" {
		t.Errorf("ticket %+v", ticket)
	}
	c.AssertDatabaseHas("ticket_replies", db.Values{"ticket_id": ticket.ID, "body": "The front desk printer won't print\nIt says offline."})

	// The ticket is written as the contact, on a login that can't sign in.
	author, err := model.Find[models.User](c.Context(), ticket.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if author.Name != "Todd Baker" || author.IsActive() || author.ClientID == nil || *author.ClientID != client.ID {
		t.Errorf("author %+v, want Todd's deactivated login", author)
	}
	c.AssertDatabaseHas("client_contacts", db.Values{"id": contact.ID, "user_id": author.ID})

	sent := twilio.texts()
	if len(sent) != 1 || sent[0].Get("To") != "+16165550123" || sent[0].Get("From") != twilioFrom || !strings.Contains(sent[0].Get("Body"), fmt.Sprintf("ticket #%d", ticket.ID)) {
		t.Fatalf("texts sent %v, want one acknowledgement", sent)
	}
	if !strings.HasSuffix(sent[0].Get("StatusCallback"), "/support/twilio/status") {
		t.Errorf("status callback %q", sent[0].Get("StatusCallback"))
	}
	// The first text a number gets names the business and says how to stop; later ones don't repeat it.
	if body := sent[0].Get("Body"); !strings.HasPrefix(body, "Tradehall: Thanks Todd") || !strings.Contains(body, "Msg & data rates may apply. Reply STOP to opt out") {
		t.Errorf("first acknowledgement %q", body)
	}
	if err := support.Change(c.Context(), &ticket, db.Values{"status": support.StatusClosed}); err != nil {
		t.Fatal(err)
	}
	postText(c, "+16165550123", "New problem: the scanner")
	if again := twilio.texts(); len(again) != 2 || strings.Contains(again[1].Get("Body"), "STOP") {
		t.Errorf("texts %v, want a second acknowledgement without the disclosures", again)
	}
}

func TestTextsThreadOntoTheOpenTicketAndStaffRepliesAreTexted(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	staff := tests.Owner(c)
	client := tests.Client(c)
	textingContact(t, c, client, "Todd Baker", "(616) 555-0123")

	postText(c, "+16165550123", "Wi-Fi is down in the shop")
	ticketID := *lastText(t, c, support.Incoming).TicketID
	postText(c, "+16165550123", "Actually just the back room")
	if second := lastText(t, c, support.Incoming); second.Outcome != support.Replied || *second.TicketID != ticketID {
		t.Fatalf("second text %+v, want a reply on #%d", second, ticketID)
	}

	ticket, _ := model.Find[support.Ticket](c.Context(), ticketID)
	c.ActingAs(staff).Post("/tickets/"+itoa(ticketID)+"/replies", url.Values{"body": {"I'll be there at 2 to reset the access point."}}).AssertRedirect("/tickets/" + itoa(ticketID))

	sent := twilio.texts()
	reply := sent[len(sent)-1]
	if reply.Get("To") != "+16165550123" || !strings.HasPrefix(reply.Get("Body"), "I'll be there at 2 to reset the access point.") || !strings.Contains(reply.Get("Body"), fmt.Sprintf("(#%d)", ticket.ID)) {
		t.Errorf("reply text %v", reply)
	}
	out := lastText(t, c, support.Outgoing)
	if out.Status != support.TextQueued && out.Status != support.TextSent || out.TwilioSID == nil || *out.UserID != staff.ID {
		t.Errorf("outgoing %+v, want sent with Twilio's SID", out)
	}

	// No email to the placeholder address of a login that can't sign in.
	mails.AssertQueuedTimes[support.ClientReplyMail](0)

	// Internal notes stay off the phone.
	before := len(twilio.texts())
	c.ActingAs(staff).Post("/tickets/"+itoa(ticketID)+"/replies", url.Values{"body": {"Their AP is a U6-Lite."}, "internal": {"true"}})
	if len(twilio.texts()) != before {
		t.Error("an internal note was texted")
	}
}

func TestATextNamingATicketGoesOnIt(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	client, contact, ticket := openTicket(t, c)
	phone := "616-555-0199"
	if err := model.Create(c.Context(), &models.ClientContact{ClientID: client.ID, UserID: &contact.ID, Name: contact.Name, Phone: &phone}); err != nil {
		t.Fatal(err)
	}

	postText(c, "+16165550199", "Any update on #"+itoa(ticket.ID)+"?")

	in := lastText(t, c, support.Incoming)
	if in.Outcome != support.Replied || *in.TicketID != ticket.ID || *in.UserID != contact.ID {
		t.Fatalf("text %+v, want a reply on #%d from the contact's own login", in, ticket.ID)
	}
}

func TestUnknownNumbersWaitForStaffToSayWhoSentThem(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	staff := tests.Owner(c)
	client := tests.Client(c)

	postText(c, "+16165550777", "Hey it's Jake from TCB, the register is frozen")
	postText(c, "+16165550777", "Tried restarting it")
	first := lastText(t, c, support.Incoming)
	if first.Outcome != support.Triage || first.TicketID != nil {
		t.Fatalf("text %+v, want it held for triage", first)
	}
	if len(twilio.texts()) != 0 {
		t.Fatal("an unknown number was texted back")
	}

	res := c.ActingAs(staff).Get("/support/texts").AssertOK()
	tests.Page(res, "Support/Texts")
	c.ActingAs(staff).Get("/tickets").AssertOK().AssertSee(`"href":"/support/texts"`)

	c.ActingAs(staff).Post("/support/texts/"+itoa(first.ID)+"/assignment", url.Values{"client_id": {itoa(client.ID)}, "name": {"Jake"}}).AssertRedirect("/support/texts")

	contact, err := model.Query[models.ClientContact]().WhereEq("client_id", client.ID).WhereEq("name", "Jake").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if contact.Phone == nil || *contact.Phone != "(616) 555-0777" {
		t.Errorf("contact phone %v", contact.Phone)
	}
	held, _ := model.Query[support.TextMessage]().WhereEq("phone", "+16165550777").WhereEq("direction", support.Incoming).OrderBy("id").Get(c.Context())
	if len(held) != 2 || held[0].Outcome != support.Opened || held[1].Outcome != support.Replied || *held[0].TicketID != *held[1].TicketID {
		t.Fatalf("held texts %+v, want both on one new ticket in order", held)
	}

	// The number is now known, so the next text goes straight to the ticket.
	postText(c, "+16165550777", "It's working now")
	if next := lastText(t, c, support.Incoming); next.Outcome != support.Replied || *next.TicketID != *held[0].TicketID {
		t.Errorf("next text %+v", next)
	}
}

func TestStaffCanDismissATextFromAnUnknownNumber(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	postText(c, "+18005550100", "You've won a cruise")
	text := lastText(t, c, support.Incoming)

	c.ActingAs(tests.Owner(c)).Post("/support/texts/"+itoa(text.ID)+"/dismissal", nil).AssertRedirect("/support/texts")

	c.AssertDatabaseHas("text_messages", db.Values{"id": text.ID, "outcome": support.Ignored})
	c.ActingAs(tests.Owner(c)).Post("/support/texts/"+itoa(text.ID)+"/dismissal", nil).AssertStatus(http.StatusConflict)
}

func TestTextsFromANumberAtTwoClientsWaitForTriage(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	textingContact(t, c, tests.Client(c), "Todd at Craft", "616 555 0123")
	textingContact(t, c, tests.Client(c), "Todd at Other", "+1 616 555 0123")

	postText(c, "+16165550123", "Hi")

	if text := lastText(t, c, support.Incoming); text.Outcome != support.Triage || !strings.Contains(text.Detail, "2 clients") {
		t.Errorf("text %+v, want triage", text)
	}
}

func TestWebhooksNeedTwiliosSignature(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)

	form := url.Values{"MessageSid": {"SMforged"}, "From": {"+16165550123"}, "Body": {"hi"}}
	c.WithHeader("X-Twilio-Signature", "bm90IGEgc2lnbmF0dXJl").Post("/support/twilio/sms", form).AssertStatus(http.StatusForbidden)
	c.Post("/support/twilio/sms", form).AssertStatus(http.StatusForbidden)
	c.AssertDatabaseMissing("text_messages", db.Values{"twilio_sid": "SMforged"})

	off := tests.New(t)
	off.Post("/support/twilio/sms", form).AssertNotFound()
}

func TestTwilioRetryingAWebhookPostsOnce(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	textingContact(t, c, tests.Client(c), "Todd", "6165550123")

	form := url.Values{"MessageSid": {"SMsame"}, "From": {"+16165550123"}, "Body": {"Printer again"}, "NumMedia": {"0"}}
	signature := support.TwilioSignature(twilioToken, webhookURL(c, "/support/twilio/sms"), form)
	c.WithHeader("X-Twilio-Signature", signature).Post("/support/twilio/sms", form).AssertOK()
	c.WithHeader("X-Twilio-Signature", signature).Post("/support/twilio/sms", form).AssertOK()

	count, _ := model.Query[support.TicketReply]().Count(c.Context())
	if count != 1 {
		t.Errorf("%d replies, want 1", count)
	}
}

func TestStopOptsOutAndStartOptsBackIn(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	staff := tests.Owner(c)
	textingContact(t, c, tests.Client(c), "Todd", "6165550123")
	postText(c, "+16165550123", "Router is blinking red")
	ticketID := *lastText(t, c, support.Incoming).TicketID
	before := len(twilio.texts())

	postText(c, "+16165550123", "STOP", "OptOutType", "STOP")
	if stop := lastText(t, c, support.Incoming); stop.Outcome != support.Ignored || stop.TicketID != nil {
		t.Fatalf("STOP %+v, want it kept off the ticket", stop)
	}
	c.AssertDatabaseHas("text_opt_outs", db.Values{"phone": "+16165550123"})

	c.ActingAs(staff).Post("/tickets/"+itoa(ticketID)+"/replies", url.Values{"body": {"Replacing it tomorrow."}})
	if len(twilio.texts()) != before {
		t.Fatal("texted a number that replied STOP")
	}
	if out := lastText(t, c, support.Outgoing); out.Status != support.TextFailed || !strings.Contains(out.Detail, "STOP") {
		t.Errorf("outgoing %+v, want failed because of STOP", out)
	}

	postText(c, "+16165550123", "start")
	c.AssertDatabaseMissing("text_opt_outs", db.Values{"phone": "+16165550123"})

	// A plain "yes" is an answer, not an opt-in keyword.
	postText(c, "+16165550123", "Yes")
	if yes := lastText(t, c, support.Incoming); yes.Outcome != support.Replied {
		t.Errorf("yes %+v, want a reply on the ticket", yes)
	}
}

func TestTwilioRefusingBecauseOfStopRecordsTheOptOut(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	refused := httpclienttest.JSON(map[string]any{"code": 21610, "message": "Attempt to send to unsubscribed recipient"}).WithStatus(http.StatusBadRequest)
	twilio.refuse = &refused
	textingContact(t, c, tests.Client(c), "Todd", "6165550123")

	postText(c, "+16165550123", "Need help")

	c.AssertDatabaseHas("text_opt_outs", db.Values{"phone": "+16165550123"})
	if out := lastText(t, c, support.Outgoing); out.Status != support.TextFailed {
		t.Errorf("outgoing %+v", out)
	}
}

func TestPhotosInATextBecomeAttachments(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	textingContact(t, c, tests.Client(c), "Todd", "6165550123")

	postText(c, "+16165550123", "", "NumMedia", "1",
		"MediaUrl0", "https://api.twilio.com/2010-04-01/Accounts/"+twilioSID+"/Messages/MM1/Media/ME1",
		"MediaContentType0", "image/jpeg")

	in := lastText(t, c, support.Incoming)
	if in.Outcome != support.Opened {
		t.Fatalf("text %+v", in)
	}
	c.AssertDatabaseHas("ticket_replies", db.Values{"ticket_id": *in.TicketID, "body": "(Sent a photo without a message.)"})
	c.AssertDatabaseHas("ticket_attachments", db.Values{"ticket_id": *in.TicketID, "name": "text-1.jpg"})
}

func TestDeliveryUpdatesReachTheTextLog(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	textingContact(t, c, tests.Client(c), "Todd", "6165550123")
	postText(c, "+16165550123", "Hello")
	out := lastText(t, c, support.Outgoing)

	form := url.Values{"MessageSid": {*out.TwilioSID}, "MessageStatus": {"undelivered"}, "ErrorCode": {"30034"}}
	signature := support.TwilioSignature(twilioToken, webhookURL(c, "/support/twilio/status"), form)
	c.WithHeader("X-Twilio-Signature", signature).Post("/support/twilio/status", form).AssertNoContent()

	updated := lastText(t, c, support.Outgoing)
	if updated.Status != support.TextUndelivered || !strings.Contains(updated.Detail, "10DLC") {
		t.Errorf("text %+v, want undelivered with the 10DLC hint", updated)
	}
}

func TestTurningOnPortalAccessKeepsTheTextedTickets(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	mailtest.New(c)
	client := tests.Client(c)
	contact := textingContact(t, c, client, "Todd", "6165550123")
	postText(c, "+16165550123", "Printer")
	ticketID := *lastText(t, c, support.Incoming).TicketID

	contact, _ = model.Find[models.ClientContact](c.Context(), contact.ID)
	email := "todd@craft.test"
	contact.Email = &email
	if err := actions.SaveContact(c.Context(), &contact, true, tests.Owner(c)); err != nil {
		t.Fatal(err)
	}

	ticket, _ := model.Find[support.Ticket](c.Context(), ticketID)
	login, _ := model.Find[models.User](c.Context(), ticket.UserID)
	if login.Email != email || !login.IsActive() || *contact.UserID != login.ID {
		t.Errorf("login %+v, want the texting login reactivated with Todd's email", login)
	}
}

func TestTextSettingsCheckTheAccountAndKeepTheTokenSecret(t *testing.T) {
	c := tests.New(t)
	newFakeTwilio(c)
	owner := tests.Owner(c)

	tests.Page(c.ActingAs(owner).Get("/settings/texts").AssertOK(), "Support/TextSettings")

	c.ActingAs(owner).Put("/settings/texts", url.Values{"account_sid": {twilioSID}, "auth_token": {"wrong"}, "from": {"616-555-0100"}}).AssertInvalid("account_sid")
	c.ActingAs(owner).Put("/settings/texts", url.Values{"account_sid": {twilioSID}, "auth_token": {twilioToken}, "from": {"616-555-0100"}}).AssertRedirect("/settings/texts")

	saved, _, err := settings.Get[map[string]string](c.Context(), "support.texts")
	if err != nil {
		t.Fatal(err)
	}
	if saved["from"] != twilioFrom || saved["auth_token"] == "" || saved["auth_token"] == twilioToken {
		t.Errorf("saved %v, want the number in E.164 and the token encrypted", saved)
	}
	c.ActingAs(owner).Get("/settings/texts").AssertDontSee(twilioToken)

	// Leaving the token empty keeps it.
	c.ActingAs(owner).Put("/settings/texts", url.Values{"account_sid": {twilioSID}, "auth_token": {""}, "from": {"+1 616 555 0111"}}).AssertRedirect("/settings/texts")
	current, _ := support.CurrentTextSettings(c.Context())
	if current.AuthToken != twilioToken || current.From != "+16165550111" {
		t.Errorf("settings %+v", current)
	}

	staff := tests.StaffWith(c, "support.tickets.manage")
	c.ActingAs(staff).Get("/settings/texts").AssertForbidden()
}

func TestTheEnvironmentsTwilioAccountLocksTheSettingsPage(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)

	c.ActingAs(tests.Owner(c)).Put("/settings/texts", url.Values{"account_sid": {twilioSID}, "auth_token": {"x"}, "from": {"6165550100"}}).AssertInvalid("account_sid")
}

func TestSendingATestText(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)

	c.ActingAs(tests.Owner(c)).From("/settings/texts").Post("/settings/texts/test", url.Values{"to": {"616 555 0144"}}).AssertRedirect("/settings/texts")

	if sent := twilio.texts(); len(sent) != 1 || sent[0].Get("To") != "+16165550144" {
		t.Errorf("sent %v", sent)
	}
}

func TestPhoneNumbersAreReadTheWayPeopleTypeThem(t *testing.T) {
	for raw, want := range map[string]string{
		"(616) 555-0123":   "+16165550123",
		"616.555.0123":     "+16165550123",
		"1-616-555-0123":   "+16165550123",
		"+44 20 7946 0958": "+442079460958",
	} {
		if got, ok := support.PhoneNumber(raw); !ok || got != want {
			t.Errorf("PhoneNumber(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"", "555-0123", "ext 12"} {
		if got, ok := support.PhoneNumber(raw); ok {
			t.Errorf("PhoneNumber(%q) = %q, want no number", raw, got)
		}
	}
}
