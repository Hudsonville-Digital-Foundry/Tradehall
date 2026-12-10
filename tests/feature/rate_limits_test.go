package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/mailtest"

	"tradehall/modules/support"
	"tradehall/tests"
)

func TestOneAddressGetsAFewResetLinksAnHourWithoutSayingSo(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	user := tests.Owner(c)

	for range 5 {
		c.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/forgot-password")
		c.Travel(2 * time.Minute)
	}
	mail.AssertQueuedTimes[auth.ResetPasswordEmail](3)

	c.Travel(time.Hour)
	c.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/forgot-password")
	mail.AssertQueuedTimes[auth.ResetPasswordEmail](4)
}

func TestResetRequestsFromOneAddressAreLimited(t *testing.T) {
	c := tests.New(t)

	for i := range 5 {
		c.PostJSON("/forgot-password", map[string]any{"email": fmt.Sprintf("nobody%d@example.com", i)}).AssertRedirect("/forgot-password")
	}
	res := c.PostJSON("/forgot-password", map[string]any{"email": "nobody@example.com"}).AssertInvalid("email")
	if !strings.Contains(res.Body, "Too many reset requests") {
		t.Errorf("the sixth request in a minute got %s", res.Body)
	}
}

func TestGuessingResetTokensIsLimited(t *testing.T) {
	c := tests.New(t)
	user := tests.Owner(c)

	form := map[string]any{"token": "guess", "email": user.Email, "password": "a-new-Passw0rd!", "password_confirmation": "a-new-Passw0rd!"}
	for range 5 {
		res := c.PostJSON("/reset-password", form).AssertInvalid("email")
		if strings.Contains(res.Body, "Too many") {
			t.Fatalf("limited too soon: %s", res.Body)
		}
	}
	res := c.PostJSON("/reset-password", form).AssertInvalid("email")
	if !strings.Contains(res.Body, "Too many attempts") {
		t.Errorf("the sixth guess in a minute got %s", res.Body)
	}
}

func TestWrongMCPTokensAreLimitedButAskingForOneIsNot(t *testing.T) {
	c := tests.New(t)

	for range 20 {
		c.PostJSON("/mcp", rpc("tools/list", nil)).AssertUnauthorized()
	}
	for range 10 {
		c.WithToken("not-a-token").PostJSON("/mcp", rpc("tools/list", nil)).AssertUnauthorized()
	}
	res := c.WithToken("not-a-token").PostJSON("/mcp", rpc("tools/list", nil)).AssertStatus(http.StatusTooManyRequests)
	if res.Header.Get("Retry-After") == "" {
		t.Error("a limited request has no Retry-After")
	}
}

func TestEachStaffMembersAssistantsShareARequestLimit(t *testing.T) {
	c := tests.New(t)
	user := tests.StaffWith(c, "mcp.connect")
	token := personalToken(t, c, user)
	other := personalToken(t, c, tests.StaffWith(c, "mcp.connect"))

	for range 120 {
		c.WithToken(token).PostJSON("/mcp", rpc("ping", nil)).AssertOK()
	}
	c.WithToken(token).PostJSON("/mcp", rpc("ping", nil)).AssertStatus(http.StatusTooManyRequests)
	c.WithToken(other).PostJSON("/mcp", rpc("ping", nil)).AssertOK()

	c.Travel(time.Minute)
	c.WithToken(token).PostJSON("/mcp", rpc("ping", nil)).AssertOK()
}

func TestANumberTextingNonstopIsKeptButNotAnswered(t *testing.T) {
	c := withTwilio(t)
	twilio := newFakeTwilio(c)
	textingContact(t, c, tests.Client(c), "Todd Baker", "616.555.0123")

	for i := range 15 {
		postText(c, "+16165550123", fmt.Sprintf("Still broken %d", i))
		if in := lastText(t, c, support.Incoming); in.Outcome == support.Ignored {
			t.Fatalf("text %d was ignored: %+v", i+1, in)
		}
	}
	answered := len(twilio.texts())

	postText(c, "+16165550123", "Still broken 16")
	in := lastText(t, c, support.Incoming)
	if in.Outcome != support.Ignored || !strings.Contains(in.Detail, "Sent more than 15 texts") || in.TicketID != nil {
		t.Errorf("the 16th text in a few minutes was %+v", in)
	}
	if len(twilio.texts()) != answered {
		t.Errorf("the 16th text was answered: %v", twilio.texts()[answered:])
	}

	// STOP still opts out past the limit.
	postText(c, "+16165550123", "STOP")
	c.AssertDatabaseHas("text_opt_outs", map[string]any{"phone": "+16165550123"})

	c.Travel(11 * time.Minute)
	postText(c, "+16165550123", "Fixed now, thanks")
	if in := lastText(t, c, support.Incoming); in.Outcome == support.Ignored {
		t.Errorf("a text after the window was ignored: %+v", in)
	}
}

func TestTwilioStatusUpdatesAreNeverLimited(t *testing.T) {
	c := withTwilio(t)
	for i := range 40 {
		form := url.Values{"MessageSid": {fmt.Sprintf("SMstatus%026d", i)}, "To": {"+16165550123"}, "MessageStatus": {"delivered"}}
		signature := support.TwilioSignature(twilioToken, webhookURL(c, "/support/twilio/status"), form)
		res := c.WithHeader("X-Twilio-Signature", signature).Post("/support/twilio/status", form)
		if res.Status != http.StatusOK && res.Status != http.StatusNoContent {
			t.Fatalf("status update %d got %d", i+1, res.Status)
		}
	}
}
