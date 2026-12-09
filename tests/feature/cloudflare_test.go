package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"tradehall/core/models"
	"tradehall/modules/cloudflare"
	"tradehall/modules/websites"
	"tradehall/tests"
)

// analyticsFor answers the zone and Web Analytics queries with the same day of traffic: 1,000
// requests (900 from cache, 100 server errors) and 300 visits, and in Web Analytics 50 page views
// and 40 visits for shop.example with a 1.8s LCP.
func analyticsFor(query string, _ map[string]any) any {
	if strings.Contains(query, "httpRequestsAdaptiveGroups") {
		return map[string]any{"viewer": map[string]any{"zones": []any{map[string]any{"httpRequestsAdaptiveGroups": []any{
			map[string]any{"count": 900, "sum": map[string]any{"visits": 300, "edgeResponseBytes": 1_000_000}, "dimensions": map[string]any{"edgeResponseStatus": 200, "cacheStatus": "hit"}},
			map[string]any{"count": 100, "sum": map[string]any{"visits": 0, "edgeResponseBytes": 1000}, "dimensions": map[string]any{"edgeResponseStatus": 503, "cacheStatus": "miss"}},
		}}}}}
	}

	return map[string]any{"viewer": map[string]any{"accounts": []any{map[string]any{
		"rumPageloadEventsAdaptiveGroups": []any{map[string]any{"count": 1}},
		"pages": []any{
			map[string]any{"count": 50, "sum": map[string]any{"visits": 40}, "dimensions": map[string]any{"requestHost": "shop.example"}},
			map[string]any{"count": 9, "sum": map[string]any{"visits": 9}, "dimensions": map[string]any{"requestHost": "other.example"}},
		},
		"vitals": []any{map[string]any{
			"quantiles":  map[string]any{"largestContentfulPaintP75": 1_800_000, "interactionToNextPaintP75": 150_000, "cumulativeLayoutShiftP75": 0.05},
			"dimensions": map[string]any{"requestHost": "shop.example"},
		}},
	}}}}
}

func panelStats(t *testing.T, panels []map[string]any) map[string]string {
	t.Helper()
	if len(panels) != 1 || panels[0]["key"] != "cloudflare.traffic" {
		t.Fatalf("panels = %v", panels)
	}
	data, _ := panels[0]["data"].(map[string]any)
	stats, _ := data["stats"].([]any)
	found := map[string]string{}
	for _, stat := range stats {
		stat := stat.(map[string]any)
		found[stat["label"].(string)] = stat["value"].(string)
	}

	return found
}

func shopWithTraffic(t *testing.T, c *laraveltest.Client) (websites.Website, *models.Client) {
	t.Helper()
	cf := newFakeCloudflare(c)
	cf.set(func(f *fakeCloudflare) {
		f.zones = []map[string]any{zoneFor("z1", "shop.example")}
		f.graphql = analyticsFor
	})
	client := tests.Client(c)
	website := addWebsite(t, c, tests.Owner(c), client, map[string]any{"url": "https://shop.example", "monitored": false})
	connection := connect(t, c)
	if !connection.Can(cloudflare.ReadZoneAnalytics) || !connection.Can(cloudflare.ReadAccountAnalytics) {
		t.Fatalf("the check found abilities %v", connection.Abilities.V)
	}
	if _, err := cloudflare.SyncTraffic(c.Context(), website, 7); err != nil {
		t.Fatal(err)
	}

	return website, client
}

func TestWebsitesShowTheirCloudflareTraffic(t *testing.T) {
	c := tests.New(t)
	website, client := shopWithTraffic(t, c)
	c.AssertDatabaseCount("cloudflare_traffic_days", 7)
	c.AssertDatabaseHas("cloudflare_websites", db.Values{"website_id": website.ID, "zone_name": "shop.example", "last_error": nil})

	res := tests.Page(c.ActingAs(tests.StaffWith(c, websites.ViewPermission)).Get("/websites/"+itoa(website.ID)), "Websites/Show")
	stats := panelStats(t, res.Prop[[]map[string]any]("panels"))
	want := map[string]string{"Visitors": "280", "Page views": "350", "Speed": "Fast", "Requests": "7.0K", "Served from cache": "90.0%", "Server errors": "10.0%"}
	for label, value := range want {
		if stats[label] != value {
			t.Errorf("%s = %q, want %q (all: %v)", label, stats[label], value, stats)
		}
	}

	portal := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites"), "Websites/Portal")
	rows := portal.Prop[[]map[string]any]("websites")
	panels, _ := rows[0]["panels"].([]any)
	portalPanels := make([]map[string]any, len(panels))
	for i, panel := range panels {
		portalPanels[i] = panel.(map[string]any)
	}
	if shown := panelStats(t, portalPanels); len(shown) != 3 || shown["Visitors"] != "280" || shown["Speed"] != "Fast" {
		t.Fatalf("the portal showed %v", shown)
	}
	if strings.Contains(portal.Body, "Server errors") || strings.Contains(portal.Body, "Cloudflare tokens") {
		t.Fatal("staff figures reached the portal")
	}

	result, err := callTool(c, tests.Owner(c), "cloudflare_get_traffic", map[string]any{"website_id": website.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := result.(map[string]any)["visitors"]; got != int64(280) {
		t.Fatalf("cloudflare_get_traffic visitors = %v", got)
	}
}

func TestATokenWithoutAnalyticsSaysWhatToAdd(t *testing.T) {
	c := tests.New(t)
	cf := newFakeCloudflare(c)
	cf.set(func(f *fakeCloudflare) { f.zones = []map[string]any{zoneFor("z1", "shop.example")} })
	client := tests.Client(c)
	website := addWebsite(t, c, tests.Owner(c), client, map[string]any{"url": "https://www.shop.example", "monitored": false})
	connect(t, c)

	result, err := callTool(c, tests.Owner(c), "cloudflare_sync_traffic", map[string]any{"website_id": website.ID})
	if err != nil {
		t.Fatal(err)
	}
	if lastError, _ := result.(map[string]any)["last_error"].(*string); lastError == nil || !strings.Contains(*lastError, "Zone › Analytics › Read") {
		t.Fatalf("the sync reported %v", result)
	}
	c.AssertDatabaseCount("cloudflare_traffic_days", 0)

	res := tests.Page(c.ActingAs(tests.Owner(c)).Get("/websites/"+itoa(website.ID)), "Websites/Show")
	panels := res.Prop[[]map[string]any]("panels")
	if len(panels) != 1 || !strings.Contains(res.Body, "Zone › Analytics › Read") {
		t.Fatalf("the page showed %v", panels)
	}
	if rows := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites"), "Websites/Portal").
		Prop[[]map[string]any]("websites"); len(rows[0]["panels"].([]any)) != 0 {
		t.Fatal("the portal showed a panel with no figures")
	}
}

func TestCloudflareTokensAreManagedFromTheirOwnPage(t *testing.T) {
	c := tests.New(t)
	newFakeCloudflare(c)
	connection := connect(t, c)

	tests.Page(c.ActingAs(tests.Owner(c)).Get("/settings/cloudflare"), "Cloudflare/Settings")
	c.ActingAs(tests.StaffWith(c, websites.ManagePermission)).Get("/settings/cloudflare").AssertForbidden()
	c.ActingAs(tests.StaffWith(c, cloudflare.ManagePermission)).PutJSON("/settings/cloudflare/connections/"+itoa(connection.ID), map[string]any{"name": "Renamed"}).
		AssertRedirect("/settings/cloudflare")
	c.AssertDatabaseHas("cloudflare_connections", db.Values{"id": connection.ID, "name": "Renamed"})

	if listed, err := callTool(c, tests.Owner(c), "cloudflare_list_connections", nil); err != nil || strings.Contains(fmt.Sprint(listed), cfToken) {
		t.Fatalf("cloudflare_list_connections = %v, %v", listed, err)
	}

	c.ActingAs(tests.Owner(c)).Delete("/settings/cloudflare/connections/" + itoa(connection.ID)).AssertRedirect("/settings/cloudflare")
	c.AssertDatabaseCount("cloudflare_connections", 0)
}
