package feature_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"math/big"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/audit"
	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/tests"
)

// fakeProvider answers like a Pocket ID at id.example. The token endpoint signs an ID token for
// whatever the test puts in claims, with the nonce of the last sign-in Tradehall started.
type fakeProvider struct {
	key    *rsa.PrivateKey
	fake   *httpclienttest.Fake
	claims map[string]any
	nonce  string
	// signer, when set, signs instead of the provider's key, for a forged token.
	signer *rsa.PrivateKey
}

func newFakeProvider(t *testing.T, c *laraveltest.Client) *fakeProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{key: key, claims: map[string]any{"sub": "pocket-user-1", "email": "Staff@Example.com", "email_verified": true}}
	b64 := base64.RawURLEncoding.EncodeToString

	p.fake = httpclienttest.New(c).PreventStrayRequests().
		Respond("id.example/.well-known/openid-configuration", httpclienttest.JSON(map[string]any{
			"issuer":                                "https://id.example",
			"authorization_endpoint":                "https://id.example/authorize",
			"token_endpoint":                        "https://id.example/api/oidc/token",
			"userinfo_endpoint":                     "https://id.example/api/oidc/userinfo",
			"jwks_uri":                              "https://id.example/.well-known/jwks.json",
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		})).
		Respond("id.example/.well-known/jwks.json", httpclienttest.JSON(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})).
		Respond("id.example/api/oidc/token", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			form, _ := url.ParseQuery(string(req.Body))
			if user, pass, ok := basicAuth(req); !ok || user != "tradehall" || pass != "s3cret" {
				return httpclienttest.JSON(map[string]string{"error": "invalid_client"}).WithStatus(401)
			}
			if form.Get("code") != "good-code" || form.Get("code_verifier") == "" {
				return httpclienttest.JSON(map[string]string{"error": "invalid_grant"}).WithStatus(400)
			}
			return httpclienttest.JSON(map[string]any{"id_token": p.idToken(t, c), "access_token": "at", "token_type": "Bearer"})
		}))

	return p
}

func (p *fakeProvider) idToken(t *testing.T, c *laraveltest.Client) string {
	now := c.Now().Unix()
	claims := map[string]any{"iss": "https://id.example", "aud": "tradehall", "exp": now + 300, "iat": now, "nonce": p.nonce}
	for k, v := range p.claims {
		claims[k] = v
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	signed := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signed))
	key := p.key
	if p.signer != nil {
		key = p.signer
	}
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}

	return signed + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func connectSSO(t *testing.T, c *laraveltest.Client, owner *models.User, trust bool) {
	t.Helper()
	values := map[string]string{"issuer": "https://id.example/", "client_id": "tradehall", "client_secret": "s3cret", "label": "Pocket ID"}
	if trust {
		values["trust_two_factor"] = "true"
	}
	connectIntegration(c, owner, "sso", values).AssertRedirect("/settings/integrations")
}

// signInWithSSO goes to the provider and back with the code it would send, returning the
// callback's response.
func (p *fakeProvider) signIn(t *testing.T, c *laraveltest.Client) *webtest.Response {
	t.Helper()
	res := c.Get("/login/sso")
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(location.String(), "https://id.example/authorize?") {
		t.Fatalf("redirected to %q, want the provider", res.Header.Get("Location"))
	}
	q := location.Query()
	if q.Get("redirect_uri") == "" || !strings.HasSuffix(q.Get("redirect_uri"), "/login/sso/callback") || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize query %v", q)
	}
	p.nonce = q.Get("nonce")

	return c.Get("/login/sso/callback?" + url.Values{"code": {"good-code"}, "state": {q.Get("state")}}.Encode())
}

func TestConnectingSSOChecksTheProviderAndKeepsTheSecret(t *testing.T) {
	c := tests.New(t)
	newFakeProvider(t, c)
	owner := tests.Owner(c)

	connectIntegration(c, owner, "sso", map[string]string{"issuer": "id.example", "client_id": "tradehall"}).AssertInvalid("sso.issuer")
	connectIntegration(c, owner, "sso", map[string]string{"issuer": "https://other.example", "client_id": "tradehall"}).AssertInvalid("sso.issuer")
	connectSSO(t, c, owner, false)

	saved, _, _ := settings.Get[map[string]any](c.Context(), "sso.connection")
	if saved["client_secret"] == "s3cret" || saved["client_secret"] == "" || saved["issuer"] != "https://id.example" {
		t.Errorf("saved %v, want the secret encrypted and the issuer trimmed", saved)
	}
	page := c.ActingAs(owner).Get("/settings/integrations").AssertDontSee("s3cret")
	path := card(page, "sso")
	if path == "" || page.Prop[bool](path+".status.connected") != true {
		t.Fatalf("no connected sso card")
	}
	if callback := page.Prop[string](path + ".status.facts.0.value"); !strings.HasSuffix(callback, "/login/sso/callback") {
		t.Errorf("callback fact = %q", callback)
	}

	// Saving again without the secret keeps it.
	connectIntegration(c, owner, "sso", map[string]string{"issuer": "https://id.example", "client_id": "tradehall", "label": "Pocket"}).
		AssertRedirect("/settings/integrations")
	saved, _, _ = settings.Get[map[string]any](c.Context(), "sso.connection")
	if saved["client_secret"] == "" || saved["label"] != "Pocket" {
		t.Errorf("saved %v, want the secret kept", saved)
	}

	// Someone who may change integrations but not people can't see or change sign-in.
	integrator := tests.StaffWith(c, "system.integrations")
	connectIntegration(c, integrator, "sso", map[string]string{"issuer": "https://id.example", "client_id": "x"}).AssertNotFound()
}

func TestTheLoginPageOffersSSOOnceConnected(t *testing.T) {
	c := tests.New(t)
	newFakeProvider(t, c)
	owner := tests.Owner(c)

	c.Get("/login").AssertProp("sso", nil)
	c.Get("/login/sso").AssertRedirect("/login")

	connectSSO(t, c, owner, false)
	c.Post("/logout", nil)
	c.Get("/login").AssertProp("sso.label", "Pocket ID").AssertProp("sso.href", "/login/sso")
}

func TestSSOSignsInAnExistingStaffMemberAndLinksThem(t *testing.T) {
	c := tests.New(t).Freeze()
	p := newFakeProvider(t, c)
	owner := tests.Owner(c)
	connectSSO(t, c, owner, false)
	c.Post("/logout", nil)

	staff := tests.StaffWith(c, "clients.view")
	must(t, model.Update(c.Context(), staff, db.Values{"email": "staff@example.com", "email_verified_at": nil}))

	p.signIn(t, c).AssertRedirect("/").AssertAuthenticatedAs(staff)
	fresh := reload(t, c, staff.ID)
	if fresh.SSOSubject == nil || *fresh.SSOSubject != "https://id.example#pocket-user-1" || fresh.EmailVerifiedAt == nil {
		t.Fatalf("subject %v verified %v, want linked and verified", fresh.SSOSubject, fresh.EmailVerifiedAt)
	}
	c.AssertDatabaseHas("audit_log", db.Values{"action": "user.sso_signed_in", "user_id": staff.ID, "subject_id": staff.ID})

	// Later sign-ins find them by the provider's ID, even after the provider's email changes.
	c.Post("/logout", nil)
	p.claims["email"] = "renamed@example.com"
	p.signIn(t, c).AssertRedirect("/").AssertAuthenticatedAs(staff)
}

func TestSSONeverCreatesOrHijacksAnAccount(t *testing.T) {
	c := tests.New(t).Freeze()
	p := newFakeProvider(t, c)
	owner := tests.Owner(c)
	connectSSO(t, c, owner, false)
	c.Post("/logout", nil)

	// Nobody with that email: no account is made.
	p.signIn(t, c).AssertRedirect("/login").AssertSessionHas("status", "No staff account here uses staff@example.com. Ask an owner to add you first.").AssertGuest()
	c.AssertDatabaseMissing("users", db.Values{"email": "staff@example.com"})
	c.AssertDatabaseHas("audit_log", db.Values{"action": "user.sso_refused"})

	// A client contact with that email can't use staff sign-in.
	contact := tests.ContactOf(c, tests.Client(c))
	must(t, model.Update(c.Context(), contact, db.Values{"email": "staff@example.com"}))
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()

	// An account already linked to another provider account isn't taken over by email.
	staff := tests.StaffWith(c, "clients.view")
	must(t, model.Update(c.Context(), staff, db.Values{"email": "other@example.com", "sso_subject": "https://id.example#someone-else"}))
	p.claims["email"] = "other@example.com"
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()

	// Deactivated staff stay out.
	p.claims["sub"], p.claims["email"] = "someone-else", "other@example.com"
	must(t, model.Update(c.Context(), staff, db.Values{"deactivated_at": c.Now()}))
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()

	// An unverified email doesn't match anyone.
	must(t, model.Update(c.Context(), staff, db.Values{"deactivated_at": nil, "sso_subject": nil}))
	p.claims["email_verified"] = false
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()
}

func TestSSORefusesForgedOrReplayedAnswers(t *testing.T) {
	c := tests.New(t).Freeze()
	p := newFakeProvider(t, c)
	owner := tests.Owner(c)
	connectSSO(t, c, owner, false)
	c.Post("/logout", nil)
	staff := tests.StaffWith(c, "clients.view")
	must(t, model.Update(c.Context(), staff, db.Values{"email": "staff@example.com"}))

	// A callback this browser didn't start.
	c.Get("/login/sso/callback?code=good-code&state=guess").AssertRedirect("/login").AssertGuest()

	// A state that doesn't match the one sent.
	c.Get("/login/sso")
	c.Get("/login/sso/callback?code=good-code&state=wrong").AssertRedirect("/login").AssertGuest()

	// A token signed by someone else's key.
	forger, _ := rsa.GenerateKey(rand.Reader, 2048)
	p.signer = forger
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()
	p.signer = nil

	// A token for another app.
	p.claims["aud"] = "another-app"
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()
	delete(p.claims, "aud")

	// An expired token.
	p.claims["exp"] = c.Now().Unix() - 600
	p.signIn(t, c).AssertRedirect("/login").AssertGuest()
	delete(p.claims, "exp")

	// The provider saying no.
	res := c.Get("/login/sso")
	location, _ := url.Parse(res.Header.Get("Location"))
	c.Get("/login/sso/callback?error=access_denied&state="+location.Query().Get("state")).
		AssertSessionHas("status", "Pocket ID didn't sign you in: access_denied.").AssertGuest()

	p.signIn(t, c).AssertRedirect("/").AssertAuthenticatedAs(staff)
}

func TestSSOStillAsksForTwoFactorUnlessTrusted(t *testing.T) {
	c := tests.New(t).Freeze()
	p := newFakeProvider(t, c)
	owner := tests.Owner(c)
	connectSSO(t, c, owner, false)
	c.Post("/logout", nil)
	staff := tests.StaffWith(c, "clients.view")
	must(t, model.Update(c.Context(), staff, db.Values{"email": "staff@example.com"}))
	secret, _ := withTwoFactor(t, c, staff)

	p.signIn(t, c).AssertRedirect("/two-factor-challenge").AssertGuest()
	c.Post("/two-factor-challenge", url.Values{"code": {currentCode(t, c, secret)}}).AssertRedirect("/").AssertAuthenticatedAs(staff)
	c.Post("/logout", nil)

	connectSSO(t, c, owner, true)
	c.Post("/logout", nil)
	p.signIn(t, c).AssertRedirect("/").AssertAuthenticatedAs(staff)
}

func TestATrustedProviderSatisfiesARoleThatRequiresTwoFactor(t *testing.T) {
	c := tests.New(t).Freeze()
	p := newFakeProvider(t, c)
	owner := tests.Owner(c)
	connectSSO(t, c, owner, true)
	c.Post("/logout", nil)
	staff := tests.StaffWith(c, "clients.view")
	must(t, model.Update(c.Context(), staff, db.Values{"email": "staff@example.com"}))
	must(t, model.Update(c.Context(), &models.Role{ID: *staff.RoleID}, db.Values{"requires_two_factor": true}))

	p.signIn(t, c).AssertRedirect("/")
	c.Get("/clients").AssertOK()

	// A password sign-in still has to set it up.
	c.Post("/logout", nil)
	c.Post("/login", url.Values{"email": {"staff@example.com"}, "password": {"password"}})
	c.Get("/clients").AssertRedirect("/settings/two-factor")
}

func TestAnAdminCanUnlinkSSO(t *testing.T) {
	c := tests.New(t).Freeze()
	owner := tests.Owner(c)
	staff := tests.StaffWith(c, "clients.view")
	must(t, model.Update(c.Context(), staff, db.Values{"sso_subject": "https://id.example#pocket-user-1"}))
	edit := "/settings/users/" + itoa(staff.ID)

	c.ActingAs(owner).Get(edit+"/edit").AssertProp("account.sso_linked", true)
	c.ActingAs(staff).Delete(edit + "/sso").AssertForbidden()
	c.ActingAs(owner).From(edit + "/edit").Delete(edit + "/sso").AssertRedirect(edit + "/edit")
	if reload(t, c, staff.ID).SSOSubject != nil {
		t.Fatal("still linked")
	}
	entry, err := model.Query[audit.Entry]().WhereEq("action", "user.sso_unlinked").First(c.Context())
	if err != nil || entry.SubjectID == nil || *entry.SubjectID != staff.ID {
		t.Fatalf("audit entry %+v, %v", entry, err)
	}
}

func TestUsersListSaysWhoSignsInWithSSO(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	must(t, model.Update(c.Context(), owner, db.Values{"sso_subject": "https://id.example#me"}))

	result := runTool(t, c, owner, "users_list", map[string]any{})
	if !strings.Contains(result, `"sso_linked":true`) {
		t.Fatalf("users_list = %s", result)
	}
}
