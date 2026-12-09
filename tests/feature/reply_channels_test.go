package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/core/deliveries"
	"tradehall/core/models"
	"tradehall/modules/support"
	"tradehall/tests"
)

// portalContact is a client's person with a portal login and a mobile, who could hear back either way.
func portalContact(t *testing.T, c *laraveltest.Client, client *models.Client, phone string, channel models.ReplyChannel) *models.User {
	t.Helper()
	login := tests.ContactOf(c, client)
	email := login.Email
	contact := models.ClientContact{ClientID: client.ID, UserID: &login.ID, Name: login.Name, Email: &email, Phone: &phone, ReplyChannel: channel}
	if err := model.Create(c.Context(), &contact); err != nil {
		t.Fatal(err)
	}
	return login
}

func findTicket(t *testing.T, c *laraveltest.Client, id int64) support.Ticket {
	t.Helper()
	ticket, err := model.Find[support.Ticket](c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return ticket
}

func staffReply(c *laraveltest.Client, staff *models.User, ticketID int64, body string) {
	c.ActingAs(staff).Post("/tickets/"+itoa(ticketID)+"/replies", url.Values{"body": {body}}).AssertRedirect("/tickets/" + itoa(ticketID))
}

func TestATextedTicketIsAnsweredByTextOnlyEvenWithAPortalLogin(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	staff := tests.Owner(c)
	portalContact(t, c, tests.Client(c), "616-555-0123", models.ReplyByEmail)

	postText(c, "+16165550123", "Printer is jammed")
	ticketID := *lastText(t, c, support.Incoming).TicketID
	if ticket := findTicket(t, c, ticketID); ticket.Channel != models.ReplyByText {
		t.Fatalf("channel %q, want text", ticket.Channel)
	}
	before := len(twilio.texts())

	staffReply(c, staff, ticketID, "Coming by at 3.")

	if len(twilio.texts()) != before+1 {
		t.Errorf("texts %d, want the reply texted once", len(twilio.texts())-before)
	}
	mails.AssertQueuedTimes[support.ClientReplyMail](0)
}

func TestATicketFromThePortalFollowsTheContactsPreference(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	staff := tests.Owner(c)
	client := tests.Client(c)
	texter := portalContact(t, c, client, "616-555-0123", models.ReplyByText)
	emailer := portalContact(t, c, client, "616-555-0124", models.ReplyByEmail)

	textTicket, err := support.OpenTicket(c.Context(), client.ID, texter, "Wi-Fi", "Down again.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	emailTicket, err := support.OpenTicket(c.Context(), client.ID, emailer, "Laptop", "Slow.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	if textTicket.Channel != models.ReplyByText || emailTicket.Channel != models.ReplyByEmail {
		t.Fatalf("channels %q and %q, want text and email", textTicket.Channel, emailTicket.Channel)
	}

	staffReply(c, staff, textTicket.ID, "Rebooting the AP.")
	staffReply(c, staff, emailTicket.ID, "Ordering more RAM.")

	sent := twilio.texts()
	if len(sent) != 1 || sent[0].Get("To") != "+16165550123" {
		t.Errorf("texts %v, want one to the contact who prefers text", sent)
	}
	mails.AssertQueuedTimes[support.ClientReplyMail](1)
}

func TestEmailMeInsteadByTextMovesTheTicketToEmail(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	staff := tests.Owner(c)
	contact := textingContact(t, c, tests.Client(c), "Todd Baker", "616-555-0123")
	email := "todd@craft.test"
	if _, err := db.Table("client_contacts").WhereEq("id", contact.ID).Update(c.Context(), db.Values{"email": email}); err != nil {
		t.Fatal(err)
	}

	postText(c, "+16165550123", "Server room is hot")
	ticketID := *lastText(t, c, support.Incoming).TicketID
	postText(c, "+16165550123", "Can you email me instead please?")

	if ticket := findTicket(t, c, ticketID); ticket.Channel != models.ReplyByEmail || ticket.ChannelRequest != nil {
		t.Fatalf("ticket %+v, want it moved to email", ticket)
	}
	sent := twilio.texts()
	if confirm := sent[len(sent)-1].Get("Body"); !strings.Contains(confirm, "email replies") || !strings.Contains(confirm, email) {
		t.Errorf("confirmation %q, want it to name the email address", confirm)
	}
	before := len(sent)

	staffReply(c, staff, ticketID, "The AC tech is booked.")

	if len(twilio.texts()) != before {
		t.Error("the reply was texted after the switch to email")
	}
	mails.AssertQueuedTimes[support.ClientReplyMail](1)

	// And back again.
	postText(c, "+16165550123", "#"+itoa(ticketID)+" text me")
	if ticket := findTicket(t, c, ticketID); ticket.Channel != models.ReplyByText {
		t.Errorf("channel %q, want text again", ticket.Channel)
	}
}

func TestARequestInsideALongerMessageWaitsForStaff(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	mailtest.New(c)
	staff := tests.Owner(c)
	client := tests.Client(c)
	contact := portalContact(t, c, client, "616-555-0123", models.ReplyByEmail)
	ticket, err := support.OpenTicket(c.Context(), client.ID, contact, "Phones", "Desk phone has no dial tone.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := support.Reply(c.Context(), &ticket, contact, "I'm on site all week so it's easier if you text me. Also the fax line is dead.", false); err != nil {
		t.Fatal(err)
	}
	ticket = findTicket(t, c, ticket.ID)
	if ticket.Channel != models.ReplyByEmail || ticket.ChannelRequest == nil || *ticket.ChannelRequest != models.ReplyByText {
		t.Fatalf("ticket %+v, want email kept with a request for text", ticket)
	}

	c.ActingAs(staff).Put("/tickets/"+itoa(ticket.ID)+"/channel", url.Values{"channel": {"text"}}).AssertRedirect("/tickets/" + itoa(ticket.ID))
	ticket = findTicket(t, c, ticket.ID)
	if ticket.Channel != models.ReplyByText || ticket.ChannelRequest != nil {
		t.Errorf("ticket %+v, want text with the request cleared", ticket)
	}
	c.AssertDatabaseHas("activities", db.Values{"description": staff.Name + " moved ticket #" + itoa(ticket.ID) + " to text messages"})
}

func TestStaffCantMoveATicketToTextWithoutAMobile(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	_, _, ticket := openTicket(t, c)

	c.ActingAs(tests.Owner(c)).Put("/tickets/"+itoa(ticket.ID)+"/channel", url.Values{"channel": {"text"}}).AssertInvalid("channel")
	if findTicket(t, c, ticket.ID).Channel != models.ReplyByEmail {
		t.Error("the ticket moved to text with nobody to text")
	}
}

func TestClientsSwitchATicketsChannelInThePortal(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	mailtest.New(c)
	client := tests.Client(c)
	contact := portalContact(t, c, client, "616-555-0123", models.ReplyByEmail)
	ticket, err := support.OpenTicket(c.Context(), client.ID, contact, "Backups", "Did last night's run work?", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	res := tests.Page(c.ActingAs(contact).Get("/portal/tickets/"+itoa(ticket.ID)), "Support/Portal/Show")
	if reach := res.Prop[map[string]any]("reach"); reach["channel"] != "email" {
		t.Errorf("reach %v, want email", reach)
	}

	c.ActingAs(contact).Put("/portal/tickets/"+itoa(ticket.ID)+"/channel", url.Values{"channel": {"text"}}).AssertRedirect("/portal/tickets/" + itoa(ticket.ID))
	if findTicket(t, c, ticket.ID).Channel != models.ReplyByText {
		t.Error("the portal switch didn't move the ticket to text")
	}
	if len(twilio.texts()) != 0 {
		t.Error("a switch in the portal texted a confirmation")
	}

	other := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(other).Put("/portal/tickets/"+itoa(ticket.ID)+"/channel", url.Values{"channel": {"email"}}).AssertNotFound()
}

func TestRepliesFallBackWhenAChannelCantReachThem(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	staff := tests.Owner(c)
	client := tests.Client(c)
	contact := portalContact(t, c, client, "616-555-0123", models.ReplyByText)

	texted, err := support.OpenTicket(c.Context(), client.ID, contact, "Texted", "Hello", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	postText(c, "+16165550123", "STOP", "OptOutType", "STOP")
	staffReply(c, staff, texted.ID, "Answer after STOP.")
	if len(twilio.texts()) != 0 {
		t.Error("texted a number that replied STOP")
	}
	mails.AssertQueuedTimes[support.ClientReplyMail](1)

	postText(c, "+16165550123", "START")
	emailed, err := support.OpenTicket(c.Context(), client.ID, contact, "Emailed", "Hello", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	if err := support.SetChannel(c.Context(), &emailed, models.ReplyByEmail, staff); err != nil {
		t.Fatal(err)
	}
	if err := deliveries.Unsubscribe(c.Context(), deliveries.Email, contact.Email, "bounced"); err != nil {
		t.Fatal(err)
	}
	staffReply(c, staff, emailed.ID, "Answer after a bounce.")
	if sent := twilio.texts(); len(sent) != 1 || !strings.HasPrefix(sent[0].Get("Body"), "Answer after a bounce.") {
		t.Errorf("texts %v, want the reply texted since email bounced", sent)
	}
	mails.AssertQueuedTimes[support.ClientReplyMail](1)
}

func TestClientsChooseHowTheyHearBackOnTheirProfile(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	login := portalContact(t, c, client, "", models.ReplyByEmail)
	form := func(phone, channel string) url.Values {
		return url.Values{"name": {login.Name}, "email": {login.Email}, "phone": {phone}, "reply_channel": {channel}}
	}

	c.ActingAs(login).Put("/settings/profile", form("", "text")).AssertInvalid("phone")
	c.ActingAs(login).Put("/settings/profile", form("(616) 555-0177", "text")).AssertRedirect("/settings/profile")
	c.AssertDatabaseHas("client_contacts", db.Values{"user_id": login.ID, "phone": "(616) 555-0177", "reply_channel": "text"})

	// Staff profiles have no contact to change.
	staff := tests.Owner(c)
	c.ActingAs(staff).Put("/settings/profile", url.Values{"name": {"Owner"}, "email": {staff.Email}}).AssertRedirect("/settings/profile")
}

func TestStaffSetAContactsChannelAndItNeedsAMobile(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	path := "/clients/" + itoa(client.ID) + "/contacts"

	c.ActingAs(tests.Owner(c)).Post(path, url.Values{"name": {"Kim"}, "reply_channel": {"text"}}).AssertInvalid("reply_channel")
	c.ActingAs(tests.Owner(c)).Post(path, url.Values{"name": {"Kim"}, "phone": {"616 555 0188"}, "reply_channel": {"text"}})
	c.AssertDatabaseHas("client_contacts", db.Values{"name": "Kim", "reply_channel": "text"})
}

func TestToolsSwitchATicketsChannel(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	call := caller(t, c)
	ok := succeeded(t)
	staff := tests.Owner(c)
	client := tests.Client(c)
	contact := portalContact(t, c, client, "616-555-0123", models.ReplyByEmail)
	ticket, err := support.OpenTicket(c.Context(), client.ID, contact, "Email", "Hi", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	result := ok(call(staff, "support_set_channel", map[string]any{"ticket_id": ticket.ID, "channel": "text"}))
	if reach := result["reach"].(map[string]any); reach["channel"] != "text" {
		t.Errorf("reach %v, want text", reach)
	}
	got := ok(call(staff, "support_get_ticket", map[string]any{"ticket_id": ticket.ID}))
	if got["ticket"].(map[string]any)["channel"] != "text" {
		t.Errorf("ticket %v, want channel text", got["ticket"])
	}
	if _, err := call(staff, "support_set_channel", map[string]any{"ticket_id": ticket.ID, "channel": "fax"}); err == nil {
		t.Error("a channel that isn't email or text was accepted")
	}

	contactID := ok(call(staff, "clients_list_contacts", map[string]any{"client_id": client.ID}))["contacts"].([]any)[0]
	updated := ok(call(staff, "clients_update_contact", map[string]any{"client_id": client.ID, "contact_id": idOf(contactID), "reply_channel": "text"}))
	if updated["contact"].(map[string]any)["reply_channel"] != "text" {
		t.Errorf("contact %v, want reply_channel text", updated["contact"])
	}
}

func TestAskedChannelReadsRequestsToSwitch(t *testing.T) {
	for body, want := range map[string]struct {
		channel models.ReplyChannel
		sure    bool
		found   bool
	}{
		"Email me instead":                        {models.ReplyByEmail, true, true},
		"can you email me please?":                {models.ReplyByEmail, true, true},
		"#12 Text me":                             {models.ReplyByText, true, true},
		"Please switch this to text from now on.": {models.ReplyByText, true, true},
		"I prefer email":                          {models.ReplyByEmail, true, true},
		"Email is better for me, thanks!":         {models.ReplyByEmail, true, true},
		"I'm traveling, just text me the details and I'll look tonight": {"", false, false},
		"Email me the invoice":     {"", false, false},
		"Text me when you're here": {"", false, false},
		"Thanks! Going forward please reply by email since I'm at my desk": {models.ReplyByEmail, false, true},
		"Please don't text me after 6, my kids":                            {models.ReplyByEmail, false, true},
		"The printer is broken again":                                      {"", false, false},
	} {
		channel, sure, found := support.AskedChannel(body)
		if channel != want.channel || sure != want.sure || found != want.found {
			t.Errorf("AskedChannel(%q) = %q, %v, %v; want %q, %v, %v", body, channel, sure, found, want.channel, want.sure, want.found)
		}
	}
}
