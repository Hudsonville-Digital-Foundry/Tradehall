package feature_test

import (
	"strings"
	"testing"

	"tradehall/tests"
)

// Self-hosted installs send nothing to an error tracker unless the owner sets SENTRY_DSN.
func TestPagesLoadNoErrorTrackerByDefault(t *testing.T) {
	c := tests.New(t)

	page := c.NewBrowser().Get("/login").AssertOK()
	if strings.Contains(page.Body, `name="sentry-dsn"`) {
		t.Error("the login page carries a Sentry DSN with SENTRY_DSN unset")
	}
}
