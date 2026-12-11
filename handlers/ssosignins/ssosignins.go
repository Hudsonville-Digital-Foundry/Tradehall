// Package ssosignins signs staff in through the single sign-on provider connected on Settings >
// Integrations: Create sends them to the provider, and Show is where the provider sends them back.
package ssosignins

import (
	"cmp"
	"crypto/subtle"
	"log/slog"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/audit"
	"tradehall/core/sso"
	"tradehall/core/twofactor"
)

const pendingKey = "sso.pending"

// lifetime is how long someone has to finish signing in at the provider.
const lifetime = 10 * time.Minute

func Create(r *web.Request) *web.Response {
	cfg := sso.Current(r)
	if !cfg.Ready() {
		return backToLogin("Single sign-on isn't set up. Sign in with your password.")
	}

	address, pending, err := sso.Begin(r, cfg)
	if err != nil {
		slog.WarnContext(r, "sso: couldn't start a sign-in", "error", err)
		return backToLogin("Couldn't reach " + cfg.ButtonLabel() + ". Sign in with your password, or try again shortly.")
	}
	pending.ExpiresAt = date.Now(r).Add(lifetime).Unix()
	r.Session().Put(pendingKey, pending)

	return web.Redirect(address)
}

// Show finishes a sign-in the provider sent back.
func Show(r *web.Request) *web.Response {
	pending, ok := r.Session().Value[sso.Pending](pendingKey)
	r.Session().Forget(pendingKey)
	if !ok || date.Now(r).Unix() > pending.ExpiresAt {
		return backToLogin("That sign-in timed out. Try again.")
	}

	cfg := sso.Current(r)
	query := r.URL.Query()
	if !cfg.Ready() || cfg.Issuer != pending.Issuer {
		return backToLogin("Single sign-on changed while you were signing in. Try again.")
	}
	if subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(pending.State)) != 1 {
		return backToLogin("That sign-in didn't come from this browser. Try again.")
	}
	if refused := query.Get("error"); refused != "" || query.Get("code") == "" {
		return backToLogin(cfg.ButtonLabel() + " didn't sign you in: " + cmp.Or(query.Get("error_description"), refused, "it sent no code") + ".")
	}

	identity, err := sso.Finish(r, cfg, pending, query.Get("code"))
	if err != nil {
		slog.WarnContext(r, "sso: couldn't finish a sign-in", "error", err)
		return backToLogin("Couldn't sign you in with " + cfg.ButtonLabel() + ": " + err.Error() + ".")
	}

	ctx := audit.Via(r, audit.ViaWeb)
	match, err := sso.Account(ctx, cfg, identity)
	if err != nil {
		return web.Fail(err)
	}
	details := map[string]any{"provider": cfg.Issuer, "email": identity.Email, "ip": r.IP()}
	if match.Refused != "" {
		change := audit.Change{
			Action: "user.sso_refused", Summary: "Refused a " + cfg.ButtonLabel() + " sign-in for " + identity.Email + ": " + match.Refused,
			Details: details,
		}
		if match.User != nil {
			change.Subject, change.SubjectID = "user", match.User.ID
		}
		if err := audit.Record(ctx, change); err != nil {
			return web.Fail(err)
		}
		return backToLogin(match.Refused)
	}
	user := match.User
	if match.Linked {
		// Signing in this way accepts any invitation still waiting, so the old link stops working.
		if err := actions.ForgetInvitation(r, user); err != nil {
			return web.Fail(err)
		}
	}

	askTwoFactor := user.HasTwoFactor() && !cfg.TrustTwoFactor
	summary := "Signed in with " + cfg.ButtonLabel()
	switch {
	case match.Linked:
		summary += ", linking the account by its email"
	case askTwoFactor:
		summary += ", then asked for the two-factor code"
	}
	details["linked"], details["two_factor_asked"] = match.Linked, askTwoFactor
	err = audit.Record(ctx, audit.Change{
		Action: "user.sso_signed_in", Summary: summary, Subject: "user", SubjectID: user.ID, Details: details, Actor: user,
	})
	if err != nil {
		return web.Fail(err)
	}

	if askTwoFactor {
		twofactor.StartChallenge(r, user, false)
		return web.Redirect("/two-factor-challenge")
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	if cfg.TrustTwoFactor {
		twofactor.MarkProviderVerified(r)
	}

	return auth.RedirectIntendedRoute("home")
}

func backToLogin(message string) *web.Response {
	return web.RedirectRoute("login").With("status", message)
}
