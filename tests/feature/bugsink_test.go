package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/websites"
	"tradehall/tests"
)

// fakeBugsink answers like a Bugsink install with two projects, one named shop.example, accepting
// only the token good-token. Its DSNs and next links use its private host.
func fakeBugsink(c *laraveltest.Client) *httpclienttest.Fake {
	authorized := func(answer httpclienttest.Answer) httpclienttest.Answer {
		return httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("Authorization") != "Bearer good-token" {
				return httpclienttest.JSON(map[string]string{"detail": "Invalid token."}).WithStatus(http.StatusUnauthorized)
			}
			return answer
		})
	}
	now := date.Now(c.Context())
	shop := map[string]any{"id": 7, "name": "shop.example", "slug": "shop-example", "dsn": "https://abc123@bugsink.home.example/7"}
	issue := func(id, kind, value string, events int, first time.Time) map[string]any {
		return map[string]any{
			"id": id, "friendly_id": "SHOP-" + id[:1], "project": 7, "calculated_type": kind, "calculated_value": value,
			"transaction": "/checkout", "digested_event_count": events, "first_seen": first, "last_seen": now.Add(-2 * time.Hour),
			"is_resolved": false, "is_muted": false,
		}
	}

	return httpclienttest.New(c).PreventStrayRequests().
		Respond("errors.example/api/canonical/0/projects/7/event-counts/*", authorized(httpclienttest.JSON(map[string]any{
			"interval_seconds": 3600, "buckets": []map[string]any{{"count": 3}, {"count": 9}},
		}))).
		Respond("errors.example/api/canonical/0/projects/7/", authorized(httpclienttest.JSON(shop))).
		Respond("errors.example/api/canonical/0/projects/8/", authorized(httpclienttest.JSON(map[string]any{"id": 8, "name": "new", "dsn": "https://def@bugsink.home.example/8"}))).
		Respond("errors.example/api/canonical/0/projects/?cursor=2", authorized(httpclienttest.JSON(map[string]any{
			"next": nil, "results": []map[string]any{{"id": 9, "name": "Intranet", "slug": "intranet"}},
		}))).
		Respond("errors.example/api/canonical/0/projects/", authorized(httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Method == http.MethodPost {
				return httpclienttest.JSON(map[string]any{"id": "0b1d", "name": "shop.example", "team": "team-a"}).WithStatus(http.StatusCreated)
			}
			return httpclienttest.JSON(map[string]any{
				"next":    "http://bugsink.home.example/api/canonical/0/projects/?cursor=2",
				"results": []any{shop, map[string]any{"id": 8, "name": "shop.example", "slug": "shop-example-2"}},
			})
		}))).
		Respond("errors.example/api/canonical/0/teams/", authorized(httpclienttest.JSON(map[string]any{
			"next": nil, "results": []map[string]any{{"id": "team-b", "name": "Clients"}, {"id": "team-a", "name": "Agency"}},
		}))).
		Respond("errors.example/api/canonical/0/issues/*", authorized(httpclienttest.JSON(map[string]any{
			"next": nil, "results": []any{
				issue("a1b2", "TypeError", "cart is undefined", 41, now.Add(-time.Hour)),
				issue("c3d4", "", "Failed to fetch", 2, now.Add(-72*time.Hour)),
			},
		})))
}

func connectBugsink(t *testing.T, c *laraveltest.Client, owner *models.User) {
	t.Helper()
	connectIntegration(c, owner, "bugsink", map[string]string{
		"url": "https://errors.example", "token": "good-token", "dashboard_url": "https://bugsink.home.example", "ingest_url": "https://errors.example",
	}).AssertRedirect("/settings/integrations")
}

func TestConnectingBugsinkChecksTheTokenAndKeepsItSecret(t *testing.T) {
	c := tests.New(t)
	fakeBugsink(c)
	owner := tests.Owner(c)

	connectIntegration(c, owner, "bugsink", map[string]string{"url": "https://errors.example", "token": "bad"}).AssertInvalid("bugsink.token")
	connectIntegration(c, owner, "bugsink", map[string]string{"url": "https://errors.example", "token": "good-token", "ingest_url": "nope"}).
		AssertInvalid("bugsink.ingest_url")
	connectBugsink(t, c, owner)

	saved, _, _ := settings.Get[map[string]any](c.Context(), "bugsink.connection")
	if saved["token"] == "good-token" || saved["token"] == "" {
		t.Errorf("saved %v, want the token encrypted", saved)
	}
	c.ActingAs(owner).Get("/settings/integrations").AssertDontSee("good-token")
	c.ActingAs(tests.StaffWith(c, "system.integrations")).Post("/settings/integrations/bugsink/test", nil).AssertRedirect("/settings/integrations")
	if entry := lastLog(t, c, "bugsink"); !entry.OK || !strings.Contains(entry.Message, "3 projects") {
		t.Errorf("test log %+v, want both pages of projects counted", entry)
	}
}

func TestAWebsiteLinkedToBugsinkShowsItsOpenIssuesToStaffOnly(t *testing.T) {
	c := tests.New(t)
	fakeBugsink(c)
	owner := tests.Owner(c)
	connectBugsink(t, c, owner)
	client := tests.Client(c)
	website := addWebsite(t, c, owner, client, map[string]any{"monitored": false})
	show := "/websites/" + itoa(website.ID)

	c.ActingAs(owner).Get(show).AssertProp("panels.0.key", "bugsink.errors").AssertProp("panels.0.data.link_label", "Link to Bugsink")
	// Two projects are named shop.example, so none is suggested.
	tests.Page(c.ActingAs(owner).Get(show+"/bugsink"), "Bugsink/Project").AssertProp("suggested", nil)

	c.ActingAs(owner).From(show+"/bugsink").PutJSON(show+"/bugsink", map[string]any{"project_id": 7}).AssertRedirect(show + "/bugsink")
	c.AssertDatabaseHas("bugsink_projects", db.Values{"website_id": website.ID, "project_id": 7, "name": "shop.example"})

	c.ActingAs(owner).Get(show).
		AssertProp("panels.0.data.stats.0.value", "2").
		AssertProp("panels.0.data.stats.0.tone", "bad").
		AssertProp("panels.0.data.stats.1.value", "12").
		AssertProp("panels.0.data.rows.0.title", "TypeError: cart is undefined").
		AssertProp("panels.0.data.rows.0.href", "https://bugsink.home.example/issues/issue/a1b2/").
		AssertProp("panels.0.data.rows.0.badge", "New").
		AssertProp("panels.0.data.rows.1.title", "Failed to fetch").
		AssertPropMissing("panels.0.data.rows.1.badge")
	tests.Page(c.ActingAs(owner).Get(show+"/bugsink"), "Bugsink/Project").
		AssertProp("project.dsn", "https://abc123@errors.example/7").
		AssertProp("project.dashboard_url", "https://bugsink.home.example/issues/7/")

	c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites").AssertDontSee("bugsink").AssertDontSee("cart is undefined")

	viewer := tests.StaffWith(c, websites.ViewPermission)
	c.ActingAs(viewer).Delete(show + "/bugsink").AssertForbidden()
	c.ActingAs(owner).From(show + "/bugsink").Delete(show + "/bugsink").AssertRedirect(show + "/bugsink")
	c.AssertDatabaseCount("bugsink_projects", 0)
}

func TestBugsinkToolsLinkCreateAndListIssues(t *testing.T) {
	c := tests.New(t)
	api := fakeBugsink(c)
	owner := tests.Owner(c)
	connectBugsink(t, c, owner)
	website := addWebsite(t, c, owner, tests.Client(c), map[string]any{"monitored": false})

	if _, err := callTool(c, owner, "bugsink_link", map[string]any{"website_id": website.ID}); err == nil {
		t.Fatal("bugsink_link guessed between two projects named shop.example")
	}
	linked := runTool(t, c, owner, "bugsink_link", map[string]any{"website_id": website.ID, "project_id": 7})
	if !strings.Contains(linked, `"dsn":"https://abc123@errors.example/7"`) {
		t.Fatalf("bugsink_link = %s", linked)
	}
	listed := runTool(t, c, owner, "bugsink_list_projects", map[string]any{})
	if !strings.Contains(listed, `"linked_website_ids":[`+itoa(website.ID)+`]`) || !strings.Contains(listed, "Intranet") {
		t.Fatalf("bugsink_list_projects = %s", listed)
	}
	found := runTool(t, c, owner, "bugsink_list_issues", map[string]any{"website_id": website.ID, "state": "unresolved"})
	if !strings.Contains(found, `"short_id":"SHOP-a"`) || !strings.Contains(found, `"events_last_24h":12`) {
		t.Fatalf("bugsink_list_issues = %s", found)
	}
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "/issues/?") && strings.Contains(req.URL, "state=unresolved") && strings.Contains(req.URL, "project=7")
	})
	if _, err := callTool(c, owner, "bugsink_list_issues", map[string]any{"website_id": website.ID, "state": "everything"}); err == nil {
		t.Error("bugsink_list_issues took an unknown state")
	}

	created := runTool(t, c, owner, "bugsink_create_project", map[string]any{"website_id": website.ID})
	if !strings.Contains(created, `"project_id":8`) {
		t.Fatalf("bugsink_create_project = %s", created)
	}
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodPost && strings.Contains(string(req.Body), `"team":"team-a"`) && strings.Contains(string(req.Body), `"name":"shop.example"`)
	})
	runTool(t, c, owner, "bugsink_unlink", map[string]any{"website_id": website.ID})
	c.AssertDatabaseCount("bugsink_projects", 0)
}
