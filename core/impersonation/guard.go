package impersonation

import (
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

const (
	viewOnlyRefusal = "You're viewing as this contact, so nothing can be saved. Switch to acting as them from the bar at the top."
	blockedRefusal  = "Staff can't do this as a contact: paying, signing, accepting or declining, and the contact's own sign-in and settings are theirs alone."
)

// never are the paths a session refuses even when acting as the contact: payments, legal
// acceptances, and the contact's own account and connections.
var never = []string{
	"settings", "settings/*", "oauth/*", "invitations", "two-factor-challenge", "two-factor-challenge/*",
	"portal/invoices/*/pay", "portal/billing/*",
	"portal/contracts/*/sign", "portal/contracts/*/decline",
	"portal/quotes/*/accept", "portal/quotes/*/decline",
	"portal/proposals/*/accept", "portal/proposals/*/decline",
}

// own are the paths that end or change the session itself, open in either mode.
var own = []string{"impersonation", "logout"}

// Guard holds a session to its mode, logs what it changes, and ends it once its time is up. It runs
// after Inertia, so its refusals come back the way Inertia forms expect.
type Guard struct{}

func (Guard) Handle(r *web.Request, next web.Next) *web.Response {
	current, ok := Current(r)
	if !ok {
		return next(r)
	}
	user := models.CurrentUser(r)
	if user == nil || user.ID != current.UserID {
		r.Session().Forget(sessionKey)
		return next(r)
	}

	if !date.Now(r).Before(current.EndsAt) {
		if err := End(r, current, TimedOut); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
		inertia.Flash(r, "toast", "Your view of the portal ended after an hour.")

		return web.Redirect(BackTo(current))
	}
	r = r.WithContext(access.WithEnv(r, "impersonating", true))

	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		if r.Is(never...) {
			return web.Abortf(http.StatusForbidden, blockedRefusal)
		}

		return next(r)
	}

	if r.Is(own...) {
		return next(r)
	}
	if current.Mode != ActAs {
		return refuse(viewOnlyRefusal)
	}
	if r.Is(never...) {
		return refuse(blockedRefusal)
	}

	res := next(r)
	if err := Record(r, current, r.Method, r.URL.Path, res.Cause() != nil || res.Status >= 400); err != nil {
		return web.Fail(err)
	}

	return res
}

// BackTo is where staff land when a session ends: the contact's client.
func BackTo(current Session) string {
	return "/clients/" + strconv.FormatInt(current.ClientID, 10)
}

func refuse(reason string) *web.Response {
	return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "impersonation", Messages: []string{reason}}}})
}

// Banner is what every page shows during a session.
type Banner struct {
	ImpersonatorName string `json:"impersonator_name"`
	ContactName      string `json:"contact_name"`
	ClientName       string `json:"client_name"`
	Mode             string `json:"mode"`
	CanAct           bool   `json:"can_act"`
	EndsAt           string `json:"ends_at"`
}

// BannerFor is the banner for r's session in progress, or nil.
func BannerFor(r *web.Request, user *models.User) *Banner {
	current, ok := Current(r)
	if !ok || user == nil || user.ID != current.UserID {
		return nil
	}

	return &Banner{
		ImpersonatorName: current.ImpersonatorName, ContactName: current.ContactName, ClientName: current.ClientName,
		Mode: current.Mode, CanAct: current.CanAct, EndsAt: current.EndsAt.UTC().Format(time.RFC3339),
	}
}
