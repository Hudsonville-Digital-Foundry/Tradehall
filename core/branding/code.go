package branding

import (
	"context"
	"os"
	"strconv"

	"tradehall/core/settings"
)

const codeKey = "branding.code"

// Code is markup, styles, and scripts the owner adds to pages, like Formstack's custom code. It
// runs as the visitor in their browser, so only people trusted with every account may change it.
type Code struct {
	// CSS loads after the theme on the pages Head does.
	CSS string `json:"css"`
	// Head and BodyEnd are raw HTML for analytics, chat widgets, and other scripts.
	Head    string `json:"head"`
	BodyEnd string `json:"body_end"`
	// The slots below are markup only: the page renders them after it loads, so scripts in them
	// don't run.
	PortalHeader string `json:"portal_header"`
	PortalFooter string `json:"portal_footer"`
	LoginFooter  string `json:"login_footer"`
	// OnStaffPages also loads CSS, Head, and BodyEnd on staff pages. They always load on the login
	// pages and the client portal.
	OnStaffPages bool `json:"on_staff_pages"`
}

func (c Code) IsEmpty() bool {
	return c.CSS == "" && c.Head == "" && c.BodyEnd == "" && c.PortalHeader == "" && c.PortalFooter == "" && c.LoginFooter == ""
}

func CurrentCode(ctx context.Context) (Code, error) {
	code, _, err := settings.Get[Code](ctx, codeKey)

	return code, err
}

func SaveCode(ctx context.Context, code Code) error {
	return settings.Put(ctx, codeKey, code)
}

// SafeMode turns every piece of custom code off, for when a script breaks the pages needed to fix
// it. Set TRADEHALL_SAFE_MODE=true and restart.
func SafeMode() bool {
	on, _ := strconv.ParseBool(os.Getenv("TRADEHALL_SAFE_MODE"))

	return on || safeModeFromDotenv
}

var safeModeFromDotenv bool

// UseSafeModeFrom reads TRADEHALL_SAFE_MODE from .env, which doesn't reach os.Getenv.
func UseSafeModeFrom(value string) {
	safeModeFromDotenv, _ = strconv.ParseBool(value)
}
