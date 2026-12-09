package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/umami"
	"tradehall/modules/websites"
	"tradehall/tests"
)

// fakeUmami answers like an Umami install with two sites, one for shop.example, accepting only the
// key umami_good.
func fakeUmami(c *laraveltest.Client) *httpclienttest.Fake {
	authorized := func(answer httpclienttest.Answer) httpclienttest.Answer {
		return httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("Authorization") != "Bearer umami_good" {
				return httpclienttest.JSON(map[string]string{"error": "Unauthorized"}).WithStatus(http.StatusUnauthorized)
			}
			return answer
		})
	}
	stats := map[string]any{
		"pageviews": 1250, "visitors": "400", "visits": 500, "bounces": 200, "totaltime": 45000,
		"comparison": map[string]any{"pageviews": 1000, "visitors": 320, "visits": 410, "bounces": 150, "totaltime": 30000},
	}

	return httpclienttest.New(c).PreventStrayRequests().
		Respond("stats.example/api/websites/site-shop/stats*", authorized(httpclienttest.JSON(stats))).
		Respond("stats.example/api/websites/site-shop/metrics*", authorized(httpclienttest.JSON([]map[string]any{
			{"x": "/", "y": 300}, {"x": "/menu", "y": 120},
		}))).
		Respond("stats.example/api/websites/site-shop", authorized(httpclienttest.JSON(map[string]any{"id": "site-shop", "name": "Shop", "domain": "shop.example"}))).
		Respond("stats.example/api/websites/site-blog", authorized(httpclienttest.JSON(map[string]any{"id": "site-blog", "name": "Blog", "domain": "blog.example"}))).
		Respond("stats.example/api/websites/missing", authorized(httpclienttest.JSON(map[string]any{"error": "Not found"}).WithStatus(http.StatusNotFound))).
		Respond("stats.example/api/websites*", authorized(httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Method == http.MethodPost {
				return httpclienttest.JSON(map[string]any{"id": "site-new", "name": "Acme: Main site", "domain": "shop.example"})
			}
			return httpclienttest.JSON(map[string]any{"data": []map[string]any{
				{"id": "site-blog", "name": "Blog", "domain": "blog.example"},
				{"id": "site-shop", "name": "Shop", "domain": "www.shop.example"},
			}, "count": 2})
		})))
}

func connectUmami(t *testing.T, c *laraveltest.Client, owner *models.User) {
	t.Helper()
	connectIntegration(c, owner, "umami", map[string]string{
		"url": "https://stats.example/", "api_key": "umami_good", "dashboard_url": "https://umami.home.example",
	}).AssertRedirect("/settings/integrations")
}

func TestConnectingUmamiChecksTheKeyAndKeepsItSecret(t *testing.T) {
	c := tests.New(t)
	fakeUmami(c)
	owner := tests.Owner(c)

	connectIntegration(c, owner, "umami", map[string]string{"url": "stats.example", "api_key": "umami_good"}).AssertInvalid("umami.url")
	connectIntegration(c, owner, "umami", map[string]string{"url": "https://stats.example", "api_key": "umami_bad"}).AssertInvalid("umami.api_key")
	connectUmami(t, c, owner)

	saved, _, _ := settings.Get[map[string]any](c.Context(), "umami.connection")
	if saved["api_key"] == "umami_good" || saved["url"] != "https://stats.example" {
		t.Errorf("saved %v, want the key encrypted and the address trimmed", saved)
	}
	page := c.ActingAs(owner).Get("/settings/integrations").AssertDontSee("umami_good")
	path := card(page, "umami")
	if path == "" || page.Prop[bool](path+".status.connected") != true {
		t.Fatalf("no connected umami card")
	}

	// Saving again without the key keeps it.
	connectIntegration(c, owner, "umami", map[string]string{"url": "https://stats.example", "script_url": "https://stats.example/s.js"}).
		AssertRedirect("/settings/integrations")
	saved, _, _ = settings.Get[map[string]any](c.Context(), "umami.connection")
	if saved["api_key"] == "" || saved["script_url"] != "https://stats.example/s.js" {
		t.Errorf("saved %v, want the key kept", saved)
	}
}

func TestAWebsiteLinkedToUmamiShowsItsTraffic(t *testing.T) {
	c := tests.New(t)
	fakeUmami(c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	website := addWebsite(t, c, owner, client, map[string]any{"monitored": false})
	show := "/websites/" + itoa(website.ID)

	// Not connected: no panel at all.
	tests.Page(c.ActingAs(owner).Get(show), "Websites/Show").AssertPropMissing("panels.0")

	connectUmami(t, c, owner)
	page := c.ActingAs(owner).Get(show).AssertProp("panels.0.key", "umami.traffic").
		AssertProp("panels.0.data.href", show+"/umami")
	if note := page.Prop[string]("panels.0.data.note"); !strings.Contains(note, "Not linked") {
		t.Fatalf("note = %q", note)
	}

	// The Umami page suggests the site with the same domain, ignoring www.
	tests.Page(c.ActingAs(owner).Get(show+"/umami"), "Umami/Site").AssertProp("suggested", "site-shop").AssertProp("site", nil)

	c.ActingAs(owner).From(show+"/umami").PutJSON(show+"/umami", map[string]any{"umami_website_id": "missing"}).AssertInvalid("umami_website_id")
	c.ActingAs(owner).From(show+"/umami").PutJSON(show+"/umami", map[string]any{"umami_website_id": "site-shop"}).AssertRedirect(show + "/umami")
	c.AssertDatabaseHas("umami_sites", db.Values{"website_id": website.ID, "umami_id": "site-shop", "name": "Shop"})

	page = c.ActingAs(owner).Get(show).
		AssertProp("panels.0.data.stats.0.value", "400").
		AssertProp("panels.0.data.stats.0.detail", "+25% on the 30 days before").
		AssertProp("panels.0.data.stats.1.value", "1,250").
		AssertProp("panels.0.data.stats.2.value", "40%").
		AssertProp("panels.0.data.stats.3.value", "1m 30s").
		AssertProp("panels.0.data.rows.0.title", "/").
		AssertProp("panels.0.data.rows.1.href", "http://shop.example/menu")
	tests.Page(c.ActingAs(owner).Get(show+"/umami"), "Umami/Site").
		AssertProp("site.dashboard_url", "https://umami.home.example/websites/site-shop").
		AssertProp("site.snippet", `<script defer src="https://stats.example/script.js" data-website-id="site-shop"></script>`)

	// Contacts see the totals in the portal, without the pages.
	c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites").AssertSee("umami.traffic").AssertSee("1,250").AssertDontSee("/menu")

	c.ActingAs(owner).From(show + "/umami").Delete(show + "/umami").AssertRedirect(show + "/umami")
	c.AssertDatabaseCount("umami_sites", 0)
}

func TestLinkingUmamiNeedsManageOnTheWebsite(t *testing.T) {
	c := tests.New(t)
	fakeUmami(c)
	owner := tests.Owner(c)
	connectUmami(t, c, owner)
	website := addWebsite(t, c, owner, tests.Client(c), map[string]any{"monitored": false})
	path := "/websites/" + itoa(website.ID) + "/umami"

	viewer := tests.StaffWith(c, websites.ViewPermission)
	tests.Page(c.ActingAs(viewer).Get(path), "Umami/Site").AssertProp("can_manage", false)
	c.ActingAs(viewer).PutJSON(path, map[string]any{"umami_website_id": "site-shop"}).AssertForbidden()
	c.ActingAs(viewer).Post(path, nil).AssertForbidden()
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get(path).AssertForbidden()
	if _, err := callTool(c, viewer, "umami_link", map[string]any{"website_id": website.ID}); err == nil {
		t.Error("umami_link ran without websites.websites.manage")
	}
	c.AssertDatabaseCount("umami_sites", 0)
}

func TestUmamiToolsLinkCreateAndReport(t *testing.T) {
	c := tests.New(t)
	api := fakeUmami(c)
	owner := tests.Owner(c)
	connectUmami(t, c, owner)
	client := tests.Client(c)
	website := addWebsite(t, c, owner, client, map[string]any{"monitored": false})

	linked := runTool(t, c, owner, "umami_link", map[string]any{"website_id": website.ID})
	if !strings.Contains(linked, `"umami_website_id":"site-shop"`) || !strings.Contains(linked, "data-website-id") {
		t.Fatalf("umami_link = %s", linked)
	}
	listed := runTool(t, c, owner, "umami_list_sites", map[string]any{})
	if !strings.Contains(listed, `"linked_website_ids":[`+itoa(website.ID)+`]`) {
		t.Fatalf("umami_list_sites = %s", listed)
	}
	stats := runTool(t, c, owner, "umami_get_stats", map[string]any{"website_id": website.ID, "days": 7})
	if !strings.Contains(stats, `"visitors":400`) || !strings.Contains(stats, `"path":"/menu"`) || !strings.Contains(stats, `"days":7`) {
		t.Fatalf("umami_get_stats = %s", stats)
	}
	if _, err := callTool(c, owner, "umami_get_stats", map[string]any{"website_id": website.ID, "days": 400}); err == nil {
		t.Error("umami_get_stats took 400 days")
	}

	runTool(t, c, owner, "umami_unlink", map[string]any{"website_id": website.ID})
	created := runTool(t, c, owner, "umami_create_site", map[string]any{"website_id": website.ID})
	if !strings.Contains(created, `"umami_website_id":"site-new"`) {
		t.Fatalf("umami_create_site = %s", created)
	}
	api.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodPost && strings.Contains(string(req.Body), `"domain":"shop.example"`) &&
			strings.Contains(string(req.Body), client.Name+": Main site")
	})
	site, err := model.Query[umami.Site]().WhereEq("website_id", website.ID).First(c.Context())
	if err != nil || site.UmamiID != "site-new" {
		t.Fatalf("site = %+v, %v", site, err)
	}
}
