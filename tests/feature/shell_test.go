package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/cache"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/tests"
	"tradehall/updates"
)

func TestTheFirstVisitSetsUpTheOwner(t *testing.T) {
	c := tests.New(t)

	c.Get("/login").AssertRedirect("/setup")
	token, _, err := cache.Get[string](c.Context(), "setup:token")
	if err != nil {
		t.Fatal(err)
	}

	c.Post("/setup", url.Values{"name": {"Olivia"}, "email": {"Owner@Example.test"}, "password": {"correct horse battery"},
		"password_confirmation": {"correct horse battery"}, "token": {"wrong"}}).AssertInvalid("token")
	c.Post("/setup", url.Values{"name": {"Olivia"}, "email": {"Owner@Example.test"}, "password": {"correct horse battery"},
		"password_confirmation": {"correct horse battery"}, "token": {token}}).AssertRedirect("/")

	owner, err := model.Query[models.User]().With("role").WhereEq("email", "owner@example.test").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if owner.Role == nil || owner.Role.Name != "Owner" {
		t.Errorf("the first account's role is %+v", owner.Role)
	}
	c.NewBrowser().Get("/setup").AssertRedirect("/login")
}

func TestStaffSignInToTheDashboardAndContactsToThePortal(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	contact := tests.ContactOf(c, tests.Client(c))

	c.Post("/login", url.Values{"email": {owner.Email}, "password": {"password"}}).AssertRedirect("/").AssertAuthenticatedAs(owner)
	c.ActingAs(owner).Get("/").AssertOK().AssertInertia("Dashboard")
	c.ActingAs(contact).Get("/").AssertRedirect("/portal")
	c.ActingAs(contact).Get("/clients").AssertForbidden()
}

func TestTheDashboardShowsEachModulesWidgetsInOrder(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	issue(t, c, tests.Client(c))

	widgets := c.ActingAs(owner).Get("/").Prop[[]map[string]any]("widgets")
	labels := []any{}
	for _, widget := range widgets {
		labels = append(labels, widget["label"])
	}
	if len(widgets) < 4 || widgets[0]["label"] != "Tickets waiting on staff" {
		t.Errorf("the dashboard's widgets start with %v", labels)
	}

	technician := tests.StaffWith(c, "support.tickets.view")
	for _, widget := range c.ActingAs(technician).Get("/").Prop[[]map[string]any]("widgets") {
		if widget["label"] == "Outstanding" || widget["label"] == "Agent actions to approve" {
			t.Errorf("a technician sees %v", widget["label"])
		}
	}
}

func TestTheOwnerRoleCannotBeEdited(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	role, err := model.Find[models.Role](c.Context(), *owner.RoleID)
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).PutJSON("/settings/roles/"+itoa(role.ID), map[string]any{"name": "Boss", "permissions": []string{"clients.view"}}).
		AssertForbidden()
}

func TestTheUpdateCheckStoresTheNewestStableRelease(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"TRADEHALL_UPDATE_CHECK": "true", "TRADEHALL_UPDATE_TOKEN": "github_pat_test"}))
	github := httpclienttest.New(c).Respond("api.github.com/*", httpclienttest.JSON([]map[string]any{
		{"tag_name": "v11.0.0-rc.1", "prerelease": true, "draft": false, "html_url": "https://github.com/r/11", "body": "RC", "published_at": "2026-12-03T00:00:00Z"},
		{"tag_name": "v10.0.0", "prerelease": false, "draft": false, "html_url": "https://github.com/r/10", "body": "What changed in v10.0.0.", "published_at": "2026-12-02T00:00:00Z"},
	}))

	c.Command("updates:check").AssertSuccessful().AssertErrorOutputContains("Tradehall 10.0.0 is available.")
	github.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasHeader("Authorization", "Bearer github_pat_test")
	})

	status, err := updates.CurrentStatus(c.Context())
	if err != nil || status.Latest == nil || status.Latest.Version != "10.0.0" {
		t.Fatalf("stored %+v, %v", status, err)
	}

	c.Command("updates:check").AssertSuccessful().AssertErrorOutputContains("within the last day")
	github.AssertSentCount(1)

	c.ActingAs(tests.Owner(c)).Get("/").AssertProp("update.version", "10.0.0")
}

func TestHostedInstallsSeeTheirOwnUpdateSteps(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"TRADEHALL_INSTALL": "hosted"}))

	c.ActingAs(tests.Owner(c)).Get("/settings/updates").AssertOK().AssertProp("install", "hosted")
}

func TestMigrateSafelyRefusesADatabaseTooOldToUpdate(t *testing.T) {
	c := tests.New(t)
	if err := settings.Put(c.Context(), "system.version", "0.0.1"); err != nil {
		t.Fatal(err)
	}

	c.Command("migrate:safely").AssertFailed().AssertErrorOutputContains("update to " + updates.MinUpgradeFrom + " first")
	c.Command("migrate:wait --timeout 1").AssertSuccessful()
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}

func TestResponsesCarryHTTPSAndReferrerHeaders(t *testing.T) {
	c := tests.New(t)
	tests.Owner(c)

	c.Get("/login").AssertHeader("Referrer-Policy", "strict-origin-when-cross-origin").AssertHeaderMissing("Strict-Transport-Security")
	c.Get("https://example.com/login").AssertHeader("Strict-Transport-Security", "max-age=31536000")
}

func TestAnExpiredFormGoesBackWithANotice(t *testing.T) {
	c := tests.New(t)
	c.ActingAs(tests.Owner(c))

	stale := c.WithoutRedirects().WithHeader("Sec-Fetch-Site", "cross-site").WithHeader("Referer", "/settings/profile")
	stale.WithHeader("X-Inertia", "true").Put("/settings/profile", url.Values{"name": {"Olivia"}}).
		AssertStatus(http.StatusSeeOther).AssertRedirect("/settings/profile")
	stale.Put("/settings/profile", url.Values{"name": {"Olivia"}}).AssertForbidden()
}
