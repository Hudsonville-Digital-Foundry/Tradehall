package sso

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"

	"go.laravel.com/urls"

	"tradehall/core/access"
	"tradehall/core/integrations"
	stored "tradehall/core/settings"
)

// Integration is the single sign-on card on Settings > Integrations.
func Integration() integrations.Integration {
	return integrations.Integration{
		Key:        "sso",
		Name:       "Single sign-on",
		Summary:    "Let staff sign in with an OpenID Connect provider, such as Pocket ID, Google, or Microsoft, beside their password.",
		Icon:       "key-round",
		Permission: access.Users,
		EnvVar:     "SSO_ISSUER",
		Guide: []string{
			"In your provider, add an OIDC client for Tradehall. Its callback (redirect) URL is this site's address followed by " + CallbackPath + ".",
			"Paste the provider's issuer address and the client's ID and secret here. Tradehall reads the provider's settings to check them.",
			"Staff then see a sign-in button on the login page. It only signs in people who already have a staff account here, matched by email the first time.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/single-sign-on.md",
		Fields: []integrations.Field{
			{Key: "issuer", Label: "Issuer address", Kind: integrations.Text, Placeholder: "https://id.example.com", Hint: "For Pocket ID, the address you open it at."},
			{Key: "client_id", Label: "Client ID", Kind: integrations.Text},
			{Key: "client_secret", Label: "Client secret", Kind: integrations.Secret, Optional: true, Hint: "Leave empty for a public client that uses PKCE only."},
			{Key: "label", Label: "Button name", Kind: integrations.Text, Optional: true, Placeholder: "Pocket ID", Hint: "Shown as \"Sign in with …\" on the login page."},
			{Key: "trust_two_factor", Label: "The provider's sign-in counts as two-factor", Kind: integrations.Checkbox, Optional: true,
				Hint: "Skip Tradehall's own two-factor code after signing in through the provider. Turn on only when the provider asks for a passkey or second factor, as Pocket ID does."},
		},
		Status:     status,
		Connect:    connect,
		Test:       test,
		Disconnect: disconnect,
	}
}

func status(ctx context.Context) (integrations.Status, error) {
	callback := integrations.Fact{Label: "Callback URL", Value: urls.To(ctx, CallbackPath)}
	if env := servicesOf(ctx).env; env.Issuer != "" {
		return integrations.Status{Connected: true, FromEnv: true, Account: env.ButtonLabel() + " (SSO_ISSUER " + env.Issuer + ")", Facts: facts(env, callback)}, nil
	}
	c, err := saved(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	result := integrations.Status{
		Connected: c.Ready(),
		Values:    integrations.Values{"issuer": c.Issuer, "client_id": c.ClientID, "label": c.Label, "trust_two_factor": checkbox(c.TrustTwoFactor)},
		Saved:     map[string]bool{"client_secret": c.ClientSecret != ""},
	}
	if result.Connected {
		result.Account = c.ButtonLabel() + " (" + c.Issuer + ")"
		result.Facts = facts(c, callback)
	}

	return result, nil
}

func facts(c Config, callback integrations.Fact) []integrations.Fact {
	twoFactor := "Tradehall still asks for its own code"
	if c.TrustTwoFactor {
		twoFactor = "The provider's sign-in counts"
	}
	client := "Confidential (client secret)"
	if c.ClientSecret == "" {
		client = "Public (PKCE only)"
	}

	return []integrations.Fact{callback, {Label: "Client", Value: client}, {Label: "Two-factor", Value: twoFactor}}
}

func checkbox(on bool) string {
	if on {
		return "true"
	}

	return ""
}

func connect(ctx context.Context, values integrations.Values) (string, error) {
	if servicesOf(ctx).env.Issuer != "" {
		return "", integrations.ErrFromEnv
	}
	current, err := saved(ctx)
	if err != nil {
		// A secret that no longer decrypts is replaced by whatever is entered now.
		current = Config{}
	}
	c := Config{
		Issuer:         trimIssuer(values.Get("issuer")),
		ClientID:       values.Get("client_id"),
		ClientSecret:   values.Get("client_secret"),
		Label:          values.Get("label"),
		TrustTwoFactor: values.Bool("trust_two_factor"),
	}
	switch {
	case !strings.HasPrefix(c.Issuer, "https://") && !strings.HasPrefix(c.Issuer, "http://"):
		return "", integrations.Refuse("issuer", "Enter the provider's address, starting with https://.")
	case c.ClientID == "":
		return "", integrations.Refuse("client_id", "Paste the client ID from your provider.")
	}
	// The saved secret belongs to the saved client; a different client starts without one.
	if c.ClientSecret == "" && c.ClientID == current.ClientID && c.Issuer == current.Issuer {
		c.ClientSecret = current.ClientSecret
	}

	provider, err := discover(ctx, c.Issuer)
	if err != nil {
		return "", integrations.Refuse("issuer", "Nothing was saved: "+err.Error()+".")
	}
	if _, err := fetchKeys(ctx, provider.JWKSURI); err != nil {
		return "", integrations.Refuse("issuer", "Nothing was saved: "+err.Error()+".")
	}
	if err := save(ctx, c); err != nil {
		return "", err
	}

	return "Staff can now sign in with " + c.ButtonLabel() + ". Add " + urls.To(ctx, CallbackPath) + " as the client's callback URL if you haven't.", nil
}

func test(ctx context.Context, _ string) (string, error) {
	c := Current(ctx)
	if !c.Ready() {
		return "", errNotConnected
	}
	provider, err := discover(ctx, c.Issuer)
	if err != nil {
		return "", err
	}
	keys, err := fetchKeys(ctx, provider.JWKSURI)
	if err != nil {
		return "", err
	}

	return cmp.Or(c.Label, "The provider") + " answers and publishes " + plural(len(keys), "signing key") + ". Sign out and use its button on the login page to try a full sign-in.", nil
}

var errNotConnected = errors.New("single sign-on isn't connected")

func disconnect(ctx context.Context) (string, error) {
	if servicesOf(ctx).env.Issuer != "" {
		return "", integrations.ErrFromEnv
	}
	if err := stored.Forget(ctx, connectionKey); err != nil {
		return "", err
	}

	return "Single sign-on is off. Staff sign in with their passwords.", nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}
