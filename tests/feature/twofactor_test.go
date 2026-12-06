package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/twofactor"
	"tradehall/tests"
)

// withTwoFactor turns two-factor on for the user and returns their secret and recovery codes.
func withTwoFactor(t *testing.T, c *laraveltest.Client, user *models.User) (string, []string) {
	t.Helper()

	secret, err := twofactor.Begin(c.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	fresh := reload(t, c, user.ID)
	codes, ok, err := twofactor.Confirm(c.Context(), &fresh, currentCode(t, c, secret))
	if err != nil || !ok {
		t.Fatalf("confirm: ok=%v err=%v", ok, err)
	}
	// The confirming code is spent, so later steps in a test start one period on.
	c.Travel(30 * time.Second)

	return secret, codes
}

func currentCode(t *testing.T, c *laraveltest.Client, secret string) string {
	t.Helper()

	code, err := twofactor.Code(secret, c.Now())
	if err != nil {
		t.Fatal(err)
	}

	return code
}

func reload(t *testing.T, c *laraveltest.Client, id int64) models.User {
	t.Helper()

	user, err := model.Find[models.User](c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return user
}

func TestSettingUpTwoFactorTakesACodeFromTheApp(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)

	c.ActingAs(owner).Post("/settings/two-factor", nil).AssertRedirect("/settings/two-factor")
	pending := reload(t, c, owner.ID)
	if pending.TwoFactorSecret == nil || pending.HasTwoFactor() {
		t.Fatal("setup should store a key without turning two-factor on")
	}

	res := c.ActingAs(&pending).Get("/settings/two-factor").AssertOK()
	if res.Prop[string]("setup.secret") != pending.TwoFactorSecret.Value {
		t.Error("the page should show the key to type into the app")
	}

	c.ActingAs(&pending).Post("/settings/two-factor/confirmation", url.Values{"code": {"000000"}}).AssertInvalid("code")

	code := currentCode(t, c, pending.TwoFactorSecret.Value)
	res = c.ActingAs(&pending).Post("/settings/two-factor/confirmation", url.Values{"code": {code}}).AssertOK()
	if codes := res.Prop[[]string]("recovery_codes"); len(codes) != 8 {
		t.Errorf("got %d recovery codes, want 8", len(codes))
	}
	if !reload(t, c, owner.ID).HasTwoFactor() {
		t.Error("two-factor should be on after a good code")
	}

	if codes := c.ActingAs(&pending).Get("/settings/two-factor").Prop[[]string]("recovery_codes"); len(codes) != 0 {
		t.Error("recovery codes should show only once")
	}
}

func TestSignInAsksForACodeOnceTwoFactorIsOn(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	secret, _ := withTwoFactor(t, c, owner)

	c.Post("/login", url.Values{"email": {owner.Email}, "password": {"password"}}).
		AssertRedirect("/two-factor-challenge").
		AssertGuest()

	c.Post("/two-factor-challenge", url.Values{"code": {"123456"}}).AssertInvalid("code").AssertGuest()

	code := currentCode(t, c, secret)
	c.Post("/two-factor-challenge", url.Values{"code": {code}}).AssertRedirect("/").AssertAuthenticatedAs(owner)

	// The same code can't sign in a second time, even within its 30 seconds.
	c.Post("/logout", nil)
	c.Post("/login", url.Values{"email": {owner.Email}, "password": {"password"}})
	c.Post("/two-factor-challenge", url.Values{"code": {code}}).AssertInvalid("code").AssertGuest()
}

func TestARecoveryCodeSignsInOnce(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	_, codes := withTwoFactor(t, c, owner)

	c.Post("/login", url.Values{"email": {owner.Email}, "password": {"password"}})
	c.Post("/two-factor-challenge", url.Values{"code": {codes[0]}}).AssertRedirect("/").AssertAuthenticatedAs(owner)

	if left := twofactor.RemainingRecoveryCodes(new(reload(t, c, owner.ID))); left != 7 {
		t.Errorf("%d recovery codes left, want 7", left)
	}

	c.Post("/logout", nil)
	c.Post("/login", url.Values{"email": {owner.Email}, "password": {"password"}})
	c.Post("/two-factor-challenge", url.Values{"code": {codes[0]}}).AssertInvalid("code").AssertGuest()
}

func TestTheChallengeNeedsAPasswordFirstAndExpires(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	secret, _ := withTwoFactor(t, c, owner)

	c.Get("/two-factor-challenge").AssertRedirect("/login")

	c.Post("/login", url.Values{"email": {owner.Email}, "password": {"password"}})
	c.Travel(6 * time.Minute)
	c.Post("/two-factor-challenge", url.Values{"code": {currentCode(t, c, secret)}}).AssertRedirect("/login").AssertGuest()
}

func TestARoleCanRequireTwoFactor(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "support.tickets.view")

	c.ActingAs(owner).Put("/settings/roles/"+itoa(*tech.RoleID)+"/two-factor", url.Values{"required": {"true"}})
	c.AssertDatabaseHas("roles", db.Values{"id": *tech.RoleID, "requires_two_factor": true})

	c.ActingAs(tech).Get("/tickets").AssertRedirect("/settings/two-factor")
	c.ActingAs(tech).Get("/settings/two-factor").AssertOK().AssertProp("required", true)

	withTwoFactor(t, c, tech)
	fresh := reload(t, c, tech.ID)
	c.ActingAs(&fresh).Get("/tickets").AssertOK()

	// Someone whose role requires it can't turn it off.
	c.ActingAs(&fresh).DeleteJSON("/settings/two-factor", map[string]string{"current_password": "password"}).AssertInvalid("current_password")
	if !reload(t, c, tech.ID).HasTwoFactor() {
		t.Error("two-factor should still be on")
	}

	// The owner's role, which the role form leaves alone, can require it too.
	c.ActingAs(owner).Put("/settings/roles/"+itoa(*owner.RoleID)+"/two-factor", url.Values{"required": {"true"}})
	c.ActingAs(owner).Get("/").AssertRedirect("/settings/two-factor")
}

func TestOnlyRoleManagersChangeTheRequirement(t *testing.T) {
	c := tests.New(t)
	tech := tests.StaffWith(c, "support.tickets.view")

	c.ActingAs(tech).Put("/settings/roles/"+itoa(*tech.RoleID)+"/two-factor", url.Values{"required": {"true"}}).AssertForbidden()
}

func TestTurningOffTwoFactorNeedsThePassword(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	withTwoFactor(t, c, owner)
	fresh := reload(t, c, owner.ID)

	c.ActingAs(&fresh).DeleteJSON("/settings/two-factor", map[string]string{"current_password": "wrong"}).AssertInvalid("current_password")
	c.ActingAs(&fresh).DeleteJSON("/settings/two-factor", map[string]string{"current_password": "password"}).AssertValid()
	if reload(t, c, owner.ID).HasTwoFactor() {
		t.Error("two-factor should be off")
	}
}

func TestAnAdminCanResetSomeoneElsesTwoFactor(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "support.tickets.view")
	withTwoFactor(t, c, tech)

	c.ActingAs(tech).Delete("/settings/users/" + itoa(tech.ID) + "/two-factor").AssertForbidden()
	c.ActingAs(owner).Delete("/settings/users/" + itoa(tech.ID) + "/two-factor")
	if reload(t, c, tech.ID).HasTwoFactor() {
		t.Error("the admin should have turned two-factor off")
	}
}

func TestCodesMatchTheRFC6238Vectors(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // "12345678901234567890"

	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		got, err := twofactor.Code(secret, time.Unix(unix, 0))
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("at %d: got %s, want %s", unix, got, want)
		}
	}
}
