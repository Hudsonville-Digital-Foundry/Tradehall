// Package sso lets staff sign in through an OpenID Connect provider, such as Pocket ID, Google, or
// Microsoft Entra ID, beside their Tradehall password.
//
// The owner connects one provider on Settings > Integrations, or sets SSO_* in the environment,
// which wins. A sign-in only reaches a staff account that already exists: the first time, it is
// matched by email and linked to the provider's subject, and after that by the subject alone, so
// renaming an email at either end can't hand the account to someone else. Nobody gets an account
// by signing in.
package sso

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/str"
	"go.laravel.com/urls"

	stored "tradehall/core/settings"
)

// CallbackPath is where the provider sends people back. It's the redirect URI to register.
const CallbackPath = "/login/sso/callback"

const connectionKey = "sso.connection"

// DefaultLabel names the provider on the sign-in button when the owner doesn't.
const DefaultLabel = "single sign-on"

// Config is the provider staff sign in with.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// Label names the provider on the sign-in button, such as "Pocket ID".
	Label string
	// TrustTwoFactor skips Tradehall's own two-factor after a provider sign-in, for a provider that
	// already asks for a passkey or second factor.
	TrustTwoFactor bool
	FromEnv        bool
}

// Ready says staff can sign in with it.
func (c Config) Ready() bool { return c.Issuer != "" && c.ClientID != "" }

// ButtonLabel is the provider's name for the sign-in button.
func (c Config) ButtonLabel() string { return cmp.Or(c.Label, DefaultLabel) }

type storedConfig struct {
	Issuer         string `json:"issuer"`
	ClientID       string `json:"client_id"`
	ClientSecret   string `json:"client_secret"`
	Label          string `json:"label"`
	TrustTwoFactor bool   `json:"trust_two_factor"`
}

// SSO is the package that reads SSO_* from the environment.
type SSO struct {
	env Config
}

func New() *SSO { return &SSO{} }

func (s *SSO) Register(app *laravel.Registrar) error {
	env := app.Env()
	s.env = Config{
		Issuer:         trimIssuer(env.String("SSO_ISSUER", "")),
		ClientID:       strings.TrimSpace(env.String("SSO_CLIENT_ID", "")),
		ClientSecret:   strings.TrimSpace(env.String("SSO_CLIENT_SECRET", "")),
		Label:          strings.TrimSpace(env.String("SSO_LABEL", "")),
		TrustTwoFactor: env.Bool("SSO_TRUSTS_TWO_FACTOR", false),
		FromEnv:        true,
	}
	if s.env.Issuer != "" && s.env.ClientID == "" {
		return errors.New("sso: SSO_ISSUER is set, but SSO_CLIENT_ID isn't")
	}
	if s.env.Issuer != "" && !strings.HasPrefix(s.env.Issuer, "https://") && !strings.HasPrefix(s.env.Issuer, "http://") {
		return errors.New("sso: SSO_ISSUER must be an http(s) address")
	}
	app.Services(s)

	return nil
}

func servicesOf(ctx context.Context) *SSO {
	return laravel.ServicesOf[*SSO](ctx)
}

// Current is the provider in use: SSO_* when SSO_ISSUER is set, otherwise what Settings >
// Integrations saved. A saved secret that no longer decrypts counts as no provider.
func Current(ctx context.Context) Config {
	if env := servicesOf(ctx).env; env.Issuer != "" {
		return env
	}
	saved, err := saved(ctx)
	if err != nil {
		slog.WarnContext(ctx, "sso: ignoring the saved provider", "error", err)
		return Config{}
	}

	return saved
}

func saved(ctx context.Context) (Config, error) {
	s, ok, err := stored.Get[storedConfig](ctx, connectionKey)
	if err != nil || !ok {
		return Config{}, err
	}
	c := Config{Issuer: s.Issuer, ClientID: s.ClientID, Label: s.Label, TrustTwoFactor: s.TrustTwoFactor}
	if s.ClientSecret != "" {
		if c.ClientSecret, err = crypt.DecryptString(ctx, s.ClientSecret); err != nil {
			return Config{}, fmt.Errorf("the saved client secret no longer decrypts (was APP_KEY changed?): %w", err)
		}
	}

	return c, nil
}

func save(ctx context.Context, c Config) error {
	s := storedConfig{Issuer: c.Issuer, ClientID: c.ClientID, Label: c.Label, TrustTwoFactor: c.TrustTwoFactor}
	if c.ClientSecret != "" {
		secret, err := crypt.EncryptString(ctx, c.ClientSecret)
		if err != nil {
			return err
		}
		s.ClientSecret = secret
	}

	return stored.Put(ctx, connectionKey, s)
}

func trimIssuer(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

// Pending is a sign-in sent to the provider, kept in the session until it comes back.
type Pending struct {
	State     string `json:"state"`
	Nonce     string `json:"nonce"`
	Verifier  string `json:"verifier"`
	Issuer    string `json:"issuer"`
	ExpiresAt int64  `json:"expires_at"`
}

// Begin returns the provider's sign-in address for a new sign-in, and what to keep until it comes
// back. It uses PKCE, a state, and a nonce, so the answer can't be replayed or swapped.
func Begin(ctx context.Context, cfg Config) (string, Pending, error) {
	provider, err := discover(ctx, cfg.Issuer)
	if err != nil {
		return "", Pending{}, err
	}
	pending := Pending{State: str.Random(40), Nonce: str.Random(40), Verifier: str.Random(64), Issuer: cfg.Issuer}
	challenge := sha256.Sum256([]byte(pending.Verifier))

	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {cfg.ClientID},
		"redirect_uri":          {urls.To(ctx, CallbackPath)},
		"scope":                 {"openid email profile"},
		"state":                 {pending.State},
		"nonce":                 {pending.Nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	separator := "?"
	if strings.Contains(provider.AuthorizationEndpoint, "?") {
		separator = "&"
	}

	return provider.AuthorizationEndpoint + separator + query.Encode(), pending, nil
}

// Identity is who the provider says signed in.
type Identity struct {
	// Subject is the provider's stable ID for the person, prefixed with the issuer, so the same
	// ID from another provider is someone else.
	Subject string
	Email   string
	Name    string
}

// Finish trades the code the provider sent back for the person's verified identity.
func Finish(ctx context.Context, cfg Config, pending Pending, code string) (Identity, error) {
	provider, err := discover(ctx, cfg.Issuer)
	if err != nil {
		return Identity{}, err
	}
	answer, err := exchange(ctx, provider, cfg, code, pending.Verifier, urls.To(ctx, CallbackPath))
	if err != nil {
		return Identity{}, err
	}
	keys, err := fetchKeys(ctx, provider.JWKSURI)
	if err != nil {
		return Identity{}, err
	}
	token, err := verifyIDToken(ctx, answer.IDToken, keys, cfg.Issuer, cfg.ClientID, pending.Nonce)
	if err != nil {
		return Identity{}, err
	}

	email, verified, name := token.Email, token.emailVerified(), token.Name
	if email == "" {
		info, err := userinfo(ctx, provider, answer.AccessToken, token.Subject)
		if err != nil {
			return Identity{}, err
		}
		email, verified, name = info.Email, info.emailVerified(), cmp.Or(name, info.Name)
	}
	if email == "" {
		return Identity{}, errors.New("the provider sent no email address; make sure the client asks for the email scope")
	}
	if !verified {
		return Identity{}, errors.New("the provider hasn't verified this email address")
	}

	return Identity{Subject: cfg.Issuer + "#" + token.Subject, Email: strings.ToLower(strings.TrimSpace(email)), Name: name}, nil
}
