package feature_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"tradehall/core/models"
	"tradehall/tests"
)

var texted = regexp.MustCompile(`^Your .+ code is (\d{6})\. Do not share this code\.$`)

// lastCode is the code in the newest text Twilio was asked to send.
func lastCode(t *testing.T, twilio *fakeTwilio) string {
	t.Helper()
	sent := twilio.texts()
	if len(sent) == 0 {
		t.Fatal("no code was texted")
	}
	match := texted.FindStringSubmatch(sent[len(sent)-1].Get("Body"))
	if match == nil {
		t.Fatalf("text %q isn't a sign-in code", sent[len(sent)-1].Get("Body"))
	}
	return match[1]
}

// withTextedCodes turns on texted codes for a portal contact at phone.
func withTextedCodes(t *testing.T, c *laraveltest.Client, twilio *fakeTwilio, user *models.User, phone string) {
	t.Helper()
	c.ActingAs(user).Post("/settings/two-factor/text", url.Values{"phone": {phone}}).AssertRedirect("/settings/two-factor")
	fresh := reload(t, c, user.ID)
	c.ActingAs(&fresh).Post("/settings/two-factor/confirmation", url.Values{"code": {lastCode(t, twilio)}}).AssertOK()
	if !reload(t, c, user.ID).HasTwoFactor() {
		t.Fatal("two-factor should be on")
	}
	c.Post("/logout", nil)
	// Setup's send counts against the spacing between codes.
	c.Travel(time.Minute)
}

func signInWithPassword(c *laraveltest.Client, user *models.User) {
	c.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirect("/two-factor-challenge").AssertGuest()
}

func TestAPortalContactTurnsOnCodesByText(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	contact := tests.ContactOf(c, tests.Client(c))

	page := c.ActingAs(contact).Get("/settings/two-factor").AssertOK()
	if !page.Prop[bool]("can_text") {
		t.Fatal("a portal contact should be offered codes by text")
	}

	c.ActingAs(contact).Post("/settings/two-factor/text", url.Values{"phone": {"616.555.0199"}}).AssertOK()
	sent := twilio.texts()
	if len(sent) != 1 || sent[0].Get("To") != "+16165550199" {
		t.Fatalf("texts %v, want one code to +16165550199", sent)
	}
	pending := reload(t, c, contact.ID)
	if !pending.TwoFactorByText() || pending.HasTwoFactor() {
		t.Fatal("setup should wait for the texted code")
	}

	if got := c.ActingAs(&pending).Get("/settings/two-factor").Prop[string]("text_setup.phone"); got != "(616) 555-0199" {
		t.Errorf("page says the code went to %q", got)
	}

	c.ActingAs(&pending).Post("/settings/two-factor/confirmation", url.Values{"code": {"000000"}}).AssertInvalid("code")
	res := c.ActingAs(&pending).Post("/settings/two-factor/confirmation", url.Values{"code": {lastCode(t, twilio)}}).AssertOK()
	if codes := res.Prop[[]string]("recovery_codes"); len(codes) != 8 {
		t.Errorf("got %d recovery codes, want 8", len(codes))
	}
	if !reload(t, c, contact.ID).HasTwoFactor() {
		t.Error("two-factor should be on after the texted code")
	}

	// Codes are secrets, so they stay off the Texts page.
	if n, err := db.Table("text_messages").Count(c.Context()); err != nil || n != 0 {
		t.Errorf("%d texts recorded (err %v), want none", n, err)
	}
}

func TestStaffAndUnsetTexting(t *testing.T) {
	t.Run("staff keep the authenticator app", func(t *testing.T) {
		c := withTwilio(t)
		newFakeTwilio(c)
		owner := tests.Owner(c)
		if c.ActingAs(owner).Get("/settings/two-factor").Prop[bool]("can_text") {
			t.Error("staff shouldn't be offered codes by text")
		}
		c.ActingAs(owner).Post("/settings/two-factor/text", url.Values{"phone": {"6165550199"}}).AssertInvalid("phone")
	})

	t.Run("no Twilio, no option", func(t *testing.T) {
		c := tests.New(t)
		contact := tests.ContactOf(c, tests.Client(c))
		if c.ActingAs(contact).Get("/settings/two-factor").Prop[bool]("can_text") {
			t.Error("texting isn't set up, so the option shouldn't show")
		}
		c.ActingAs(contact).Post("/settings/two-factor/text", url.Values{"phone": {"6165550199"}}).AssertInvalid("phone")
	})
}

func TestTheSetupFormPrefillsTheContactsPhone(t *testing.T) {
	c := withTwilio(t)
	newFakeTwilio(c)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	phone := "616-555-0142"
	if err := db.Table("client_contacts").Insert(c.Context(), db.Values{
		"client_id": client.ID, "name": contact.Name, "phone": phone, "user_id": contact.ID,
		"is_primary": false, "is_billing": false, "created_at": c.Now(), "updated_at": c.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	if got := c.ActingAs(contact).Get("/settings/two-factor").Prop[string]("phone"); got != "(616) 555-0142" {
		t.Errorf("phone prefilled as %q", got)
	}
}

func TestSignInTextsACodeOnce(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	contact := tests.ContactOf(c, tests.Client(c))
	withTextedCodes(t, c, twilio, contact, "6165550199")

	signInWithPassword(c, contact)
	page := c.Get("/two-factor-challenge").AssertOK()
	if !page.Prop[bool]("by_text") || page.Prop[string]("delivery.to") != "(•••) •••-0199" {
		t.Fatal("the challenge should say the code went to their phone")
	}
	c.Get("/two-factor-challenge").AssertOK()
	if n := len(twilio.texts()); n != 2 {
		t.Fatalf("%d texts, want setup's and one sign-in code", n)
	}
	code := lastCode(t, twilio)

	c.Post("/two-factor-challenge", url.Values{"code": {"000000"}}).AssertInvalid("code").AssertGuest()
	c.Post("/two-factor-challenge", url.Values{"code": {code}}).AssertRedirect("/").AssertAuthenticatedAs(contact)

	// A code signs in once.
	c.Post("/logout", nil)
	c.Travel(time.Minute)
	signInWithPassword(c, contact)
	c.Post("/two-factor-challenge", url.Values{"code": {code}}).AssertInvalid("code").AssertGuest()
}

func TestARecoveryCodeStillWorksForTextedCodes(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	contact := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(contact).Post("/settings/two-factor/text", url.Values{"phone": {"6165550199"}})
	fresh := reload(t, c, contact.ID)
	codes := c.ActingAs(&fresh).Post("/settings/two-factor/confirmation", url.Values{"code": {lastCode(t, twilio)}}).Prop[[]string]("recovery_codes")
	c.Post("/logout", nil)

	signInWithPassword(c, contact)
	c.Post("/two-factor-challenge", url.Values{"code": {codes[0]}}).AssertRedirect("/").AssertAuthenticatedAs(contact)
}

func TestAnOptedOutPhoneGetsTheCodeByEmail(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	contact := tests.ContactOf(c, tests.Client(c))
	withTextedCodes(t, c, twilio, contact, "6165550199")
	postText(c, "+16165550199", "STOP")

	signInWithPassword(c, contact)
	page := c.Get("/two-factor-challenge").AssertOK()
	if !page.Prop[bool]("delivery.by_email") || !strings.Contains(page.Prop[string]("delivery.reason"), "STOP") {
		t.Fatalf("delivery %v, want an email explaining the STOP", page.Prop[map[string]any]("delivery"))
	}
	if n := len(twilio.texts()); n != 1 {
		t.Fatalf("%d texts, want only setup's", n)
	}

	emails := mails.Emails()
	if len(emails) != 1 || emails[0].To[0].Email != contact.Email {
		t.Fatalf("%d emails, want one code to %s", len(emails), contact.Email)
	}
	code := regexp.MustCompile(`code is (\d{6})`).FindStringSubmatch(emails[0].Text)
	if code == nil {
		t.Fatalf("email %q has no code", emails[0].Text)
	}
	c.Post("/two-factor-challenge", url.Values{"code": {code[1]}}).AssertRedirect("/").AssertAuthenticatedAs(contact)
}

func TestTwilioSayingUnsubscribedFallsBackToEmail(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	mails := mailtest.New(c)
	contact := tests.ContactOf(c, tests.Client(c))
	withTextedCodes(t, c, twilio, contact, "6165550199")
	refused := httpclienttest.JSON(map[string]any{"code": 21610, "message": "Attempt to send to unsubscribed recipient"}).WithStatus(http.StatusBadRequest)
	twilio.refuse = &refused

	signInWithPassword(c, contact)
	if !c.Get("/two-factor-challenge").Prop[bool]("delivery.by_email") {
		t.Error("the code should have gone by email")
	}
	if len(mails.Emails()) != 1 {
		t.Error("want the code emailed")
	}
	if n, _ := db.Table("text_opt_outs").WhereEq("phone", "+16165550199").Count(c.Context()); n != 1 {
		t.Error("Twilio's refusal should record the opt-out")
	}
}

func TestCodeSendsAreLimited(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	contact := tests.ContactOf(c, tests.Client(c))
	withTextedCodes(t, c, twilio, contact, "6165550199")

	signInWithPassword(c, contact)
	c.Post("/two-factor-challenge/code", nil).AssertInvalid("code")
	if n := len(twilio.texts()); n != 2 {
		t.Fatalf("%d texts, want a second send refused", n)
	}

	for range 4 {
		c.Travel(31 * time.Second)
		c.Post("/two-factor-challenge/code", nil).AssertValid()
	}
	if n := len(twilio.texts()); n != 6 {
		t.Fatalf("%d texts, want 6 in the hour", n)
	}

	c.Travel(31 * time.Second)
	signInWithPassword(c, contact)
	if wait := c.Get("/two-factor-challenge").Prop[string]("wait"); !strings.Contains(wait, "minutes") {
		t.Errorf("wait %q, want the page to say how long", wait)
	}
	if n := len(twilio.texts()); n != 6 {
		t.Errorf("%d texts, want the hourly cap to hold at 6", n)
	}
}

func TestACodeWearsOutAndExpires(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	contact := tests.ContactOf(c, tests.Client(c))

	c.ActingAs(contact).Post("/settings/two-factor/text", url.Values{"phone": {"6165550199"}})
	code := lastCode(t, twilio)
	for range 5 {
		c.ActingAs(contact).Post("/settings/two-factor/confirmation", url.Values{"code": {"000000"}}).AssertInvalid("code")
	}
	c.ActingAs(contact).Post("/settings/two-factor/confirmation", url.Values{"code": {code}}).AssertInvalid("code")

	c.Travel(time.Minute)
	c.ActingAs(contact).Post("/settings/two-factor/text", url.Values{"phone": {"6165550199"}})
	code = lastCode(t, twilio)
	c.Travel(11 * time.Minute)
	c.ActingAs(contact).Post("/settings/two-factor/confirmation", url.Values{"code": {code}}).AssertInvalid("code")
	if reload(t, c, contact.ID).HasTwoFactor() {
		t.Error("a worn-out or expired code shouldn't turn two-factor on")
	}
}

func TestTurningOffTextedCodesForgetsThePhone(t *testing.T) {
	c := withTwilio(t).Freeze()
	twilio := newFakeTwilio(c)
	contact := tests.ContactOf(c, tests.Client(c))
	withTextedCodes(t, c, twilio, contact, "6165550199")

	fresh := reload(t, c, contact.ID)
	c.ActingAs(&fresh).DeleteJSON("/settings/two-factor", map[string]string{"current_password": "password"}).AssertValid()
	off := reload(t, c, contact.ID)
	if off.HasTwoFactor() || off.TwoFactorPhone != nil || off.TwoFactorMethod != nil {
		t.Error("turning off should forget the method and phone")
	}
}
