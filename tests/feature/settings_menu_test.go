package feature_test

import (
	"fmt"
	"testing"

	"tradehall/tests"
)

func TestTheSettingsMenuIsGroupedWithRelatedPagesAsTabs(t *testing.T) {
	c := tests.New(t)

	sections := c.ActingAs(tests.Owner(c)).Get("/settings").Prop[[]map[string]any]("settings_sections")
	groups := []any{}
	parents := map[any]any{}
	for _, section := range sections {
		if len(groups) == 0 || groups[len(groups)-1] != section["group"] {
			groups = append(groups, section["group"])
		}
		parents[section["href"]] = section["parent"]
	}

	if want := "[account team workspace services connections system]"; fmt.Sprint(groups) != want {
		t.Errorf("the settings groups run %v, want %v", groups, want)
	}
	for href, parent := range map[string]string{
		"/settings/branding/theme": "/settings/branding",
		"/settings/sent-email":     "/settings/email",
		"/settings/check-access":   "/settings/roles",
		"/settings/backups":        "/settings/storage",
		"/settings/two-factor":     "/settings/password",
	} {
		if parents[href] != parent {
			t.Errorf("%s is a tab of %v, want %s", href, parents[href], parent)
		}
	}
	if parents["/settings/integrations"] != nil {
		t.Errorf("integrations is a tab of %v", parents["/settings/integrations"])
	}
}

func TestATabWhoseParentIsHiddenTakesItsPlaceInTheMenu(t *testing.T) {
	c := tests.New(t)
	designer := tests.StaffWith(c, "branding.code")

	sections := c.ActingAs(designer).Get("/settings").Prop[[]map[string]any]("settings_sections")
	for _, section := range sections {
		if section["href"] == "/settings/branding/code" && section["parent"] != nil {
			t.Errorf("custom code stays a tab of %v for someone who can't open it", section["parent"])
		}
	}
}

func TestTheCommandPaletteFindsSettingsPages(t *testing.T) {
	c := tests.New(t)

	c.ActingAs(tests.Owner(c)).Get("/search?q=stripe").
		AssertJSONFragment(map[string]any{"kind": "Setting", "title": "Integrations", "href": "/settings/integrations"})
	c.ActingAs(tests.Owner(c)).Get("/search?q=dark+mode").
		AssertJSONFragment(map[string]any{"kind": "Setting", "title": "Theme"})

	technician := tests.StaffWith(c, "support.tickets.view")
	c.ActingAs(technician).Get("/search?q=stripe").AssertJSONPath("results", []any{})
}

func TestIntegrationsLinksFollowPermission(t *testing.T) {
	c := tests.New(t)

	owner := c.ActingAs(tests.Owner(c)).Get("/").Prop[map[string]any]("auth.user")
	if owner["can_integrations"] != true {
		t.Fatalf("owner can_integrations = %v, want true", owner["can_integrations"])
	}
	staff := c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/").Prop[map[string]any]("auth.user")
	if staff["can_integrations"] != false {
		t.Fatalf("staff can_integrations = %v, want false", staff["can_integrations"])
	}
}
