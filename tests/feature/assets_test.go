package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/modules/assets"
	"tradehall/tests"
)

func addSite(t *testing.T, c *laraveltest.Client, user *models.User, client *models.Client, name string) assets.Site {
	t.Helper()
	c.ActingAs(user).From("/clients/"+itoa(client.ID)+"/assets").PostJSON("/assets/sites", map[string]any{
		"client_id": client.ID, "name": name, "address": "1 Main St\nHudsonville, MI",
	}).AssertRedirect("/clients/" + itoa(client.ID) + "/assets")
	site, err := model.Query[assets.Site]().WhereEq("client_id", client.ID).WhereEq("name", name).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return site
}

func addAsset(t *testing.T, c *laraveltest.Client, user *models.User, client *models.Client, values map[string]any) assets.Asset {
	t.Helper()
	body := map[string]any{
		"client_id": client.ID, "name": "FRONT-PC", "kind": "workstation", "status": "in_use", "manufacturer": "Dell",
		"model": "OptiPlex 7010", "serial": "5XK2Q73", "assigned_to": "Front desk", "ip_address": "10.0.0.20",
		"notes": "Under the desk.", "portal_visible": true,
	}
	for key, value := range values {
		body[key] = value
	}
	c.ActingAs(user).PostJSON("/assets", body).AssertRedirectContains("/assets/")
	asset, err := model.Query[assets.Asset]().WhereEq("client_id", client.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return asset
}

func TestStaffKeepSitesAndAssetsAndClientsSeeTheirEquipment(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	other := tests.Client(c)
	site := addSite(t, c, owner, client, "Main office")
	otherSite := addSite(t, c, owner, other, "Elsewhere")

	c.ActingAs(owner).PostJSON("/assets", map[string]any{
		"client_id": client.ID, "site_id": otherSite.ID, "name": "Wrong", "kind": "laptop", "status": "in_use",
	}).AssertInvalid("site_id")

	asset := addAsset(t, c, owner, client, map[string]any{"site_id": site.ID, "warranty_ends_on": date.Today(c.Context()).AddDays(20).String()})
	addAsset(t, c, owner, client, map[string]any{"name": "OLD-PC", "serial": "OLD1", "status": "retired"})
	addAsset(t, c, owner, client, map[string]any{"name": "Hidden NVR", "kind": "camera", "serial": "NVR1", "portal_visible": false})

	show := tests.Page(c.ActingAs(owner).Get("/assets/"+itoa(asset.ID)), "Assets/Show")
	if show.Prop[string]("asset.site") != "Main office" || show.Prop[string]("asset.ip_address") != "10.0.0.20" {
		t.Fatalf("the asset page showed %s", show.Body)
	}
	tab := tests.Page(c.ActingAs(owner).Get("/clients/"+itoa(client.ID)+"/assets"), "Assets/ClientTab")
	if !strings.Contains(tab.Body, `"assets":1`) || !strings.Contains(tab.Body, "OLD-PC") {
		t.Fatalf("the client tab showed %s", tab.Body)
	}
	if dashboard := c.ActingAs(owner).Get("/"); !strings.Contains(dashboard.Body, "Warranty ends in 20 days") {
		t.Fatal("the dashboard didn't list the warranty ending")
	}

	portal := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/assets"), "Assets/Portal")
	if !strings.Contains(portal.Body, "FRONT-PC") || strings.Contains(portal.Body, "10.0.0.20") || strings.Contains(portal.Body, "Under the desk") ||
		strings.Contains(portal.Body, "OLD-PC") || strings.Contains(portal.Body, "Hidden NVR") {
		t.Fatalf("the portal showed %s", portal.Body)
	}
	c.ActingAs(tests.ContactOf(c, other)).Get("/portal/assets").AssertOK()

	c.ActingAs(owner).PutJSON("/assets/"+itoa(asset.ID), map[string]any{
		"client_id": other.ID, "site_id": site.ID, "name": "FRONT-PC", "kind": "workstation", "status": "spare", "portal_visible": true,
	}).AssertInvalid("site_id")
	c.ActingAs(owner).PutJSON("/assets/"+itoa(asset.ID), map[string]any{
		"client_id": other.ID, "name": "FRONT-PC", "kind": "workstation", "status": "spare", "portal_visible": true,
	}).AssertRedirect("/assets/" + itoa(asset.ID))
	c.AssertDatabaseHas("assets", db.Values{"id": asset.ID, "client_id": other.ID, "site_id": nil, "status": "spare"})

	c.ActingAs(owner).From("/clients/" + itoa(client.ID) + "/assets").Delete("/assets/sites/" + itoa(site.ID)).AssertRedirect("/clients/" + itoa(client.ID) + "/assets")
	c.AssertDatabaseMissing("asset_sites", db.Values{"id": site.ID})
}

func TestImportingACSVAddsAndUpdatesAssetsOrSavesNothing(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	existing := addAsset(t, c, owner, client, map[string]any{"serial": "5XK2Q73", "assigned_to": "Front desk"})

	bad := "Name,Type,Serial,Warranty ends\nGood,Laptop,AAA,2027-01-31\n,Desktop,BBB,\nBad date,Desktop,CCC,someday\n"
	res := c.ActingAs(owner).PostJSON("/assets/imports", map[string]any{"client_id": client.ID, "csv": bad})
	res.AssertInvalid("csv")
	if !strings.Contains(res.Body, "Row 3") || !strings.Contains(res.Body, "Row 4") {
		t.Fatalf("the import didn't list both bad rows: %s", res.Body)
	}
	c.AssertDatabaseCount("assets", 1)

	good := "\ufeffDevice Name,Device Type,Location,Make,Model,Service Tag,User,Purchase Date,Warranty Expires,Notes\n" +
		"MGR-LAPTOP,Laptop,Main office,Lenovo,ThinkPad T14,PF3ABC,Dana,3/4/2024,3/4/2027,\n" +
		"Office switch,Ubiquiti Switch,Main office,Ubiquiti,USW Pro 24,F4E2C6,,,,\n" +
		"FRONT-PC,Desktop,Front,,,5xk2q73,Reception,,2027-06-30,Moved to reception\n" +
		"\n"
	c.ActingAs(owner).PostJSON("/assets/imports", map[string]any{"client_id": client.ID, "csv": good}).
		AssertRedirect("/clients/" + itoa(client.ID) + "/assets")
	c.AssertDatabaseCount("assets", 3)
	c.AssertDatabaseCount("asset_sites", 2)
	c.AssertDatabaseHas("assets", db.Values{"serial": "PF3ABC", "kind": "laptop", "manufacturer": "Lenovo", "assigned_to": "Dana", "purchased_on": "2024-03-04", "warranty_ends_on": "2027-03-04"})
	c.AssertDatabaseHas("assets", db.Values{"name": "Office switch", "kind": "network"})
	c.AssertDatabaseHas("assets", db.Values{"id": existing.ID, "assigned_to": "Reception", "manufacturer": "Dell", "model": "OptiPlex 7010", "warranty_ends_on": "2027-06-30"})

	imported, err := callTool(c, owner, "assets_import", map[string]any{"client_id": client.ID, "csv": "Name,Serial,Status\nMGR-LAPTOP,PF3ABC,retired\n"})
	if err != nil {
		t.Fatal(err)
	}
	if result := imported.(assets.Imported); result.Updated != 1 || result.Added != 0 {
		t.Fatalf("assets_import did %+v", result)
	}
	c.AssertDatabaseHas("assets", db.Values{"serial": "PF3ABC", "status": "retired", "assigned_to": "Dana"})
}

func TestWarrantyRemindersFireOncePerThresholdAndSkipRetired(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	today := date.Today(c.Context())
	addAsset(t, c, owner, client, map[string]any{"serial": "A1", "warranty_ends_on": today.AddDays(30).String()})
	addAsset(t, c, owner, client, map[string]any{"serial": "A2", "warranty_ends_on": today.AddDays(10).String(), "status": "retired"})
	stale := addAsset(t, c, owner, client, map[string]any{"serial": "A3", "warranty_ends_on": today.AddDays(-60).String()})

	remind := func() int {
		sent, err := assets.Remind(c.Context())
		if err != nil {
			t.Fatal(err)
		}
		return sent
	}
	if sent := remind(); sent != 1 {
		t.Fatalf("the first run sent %d reminders, want the 30 day one", sent)
	}
	c.AssertDatabaseHas("assets", db.Values{"id": stale.ID, "warranty_reminder": 0})
	if sent := remind(); sent != 0 {
		t.Fatalf("a second run the same day sent %d", sent)
	}
	c.Travel(23 * 24 * time.Hour)
	if sent := remind(); sent != 1 {
		t.Fatalf("seven days out sent %d", sent)
	}
	c.Travel(8 * 24 * time.Hour)
	if sent := remind(); sent != 1 {
		t.Fatalf("after it ended sent %d", sent)
	}
	c.AssertDatabaseHas("assets", db.Values{"serial": "A1", "warranty_reminder": 0})
}

func TestAssetsFollowAssignedClientsAndHaveTools(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, assets.ViewPermission, assets.ManagePermission)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	theirAsset := addAsset(t, c, owner, theirs, map[string]any{"name": "THEIRS-PC"})
	theirSite := addSite(t, c, owner, theirs, "Their office")

	site, err := callTool(c, tech, "assets_create_site", map[string]any{"client_id": mine.ID, "name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	siteID := site.(map[string]any)["site"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, tech, "assets_update_site", map[string]any{"site_id": siteID, "address": "2 Elm St"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("asset_sites", db.Values{"id": siteID, "name": "Shop", "address": "2 Elm St"})
	if _, err := callTool(c, tech, "assets_update_site", map[string]any{"site_id": theirSite.ID, "name": "Mine now"}); err == nil {
		t.Error("assets_update_site changed a site of a client they aren't assigned to")
	}

	created, err := callTool(c, tech, "assets_create", map[string]any{"client_id": mine.ID, "site_id": siteID, "name": "SHOP-POS", "kind": "workstation", "serial": "POS1"})
	if err != nil {
		t.Fatal(err)
	}
	assetID := created.(map[string]any)["asset"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, tech, "assets_create", map[string]any{"client_id": mine.ID, "site_id": theirSite.ID, "name": "X"}); err == nil {
		t.Error("assets_create placed an asset at another client's site")
	}
	if _, err := callTool(c, tech, "assets_create", map[string]any{"client_id": theirs.ID, "name": "Sneaky"}); err == nil {
		t.Error("assets_create added an asset for a client they aren't assigned to")
	}
	if _, err := callTool(c, tech, "assets_update", map[string]any{"asset_id": assetID, "assigned_to": "Cashier", "warranty_ends_on": "2027-01-01"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("assets", db.Values{"id": assetID, "assigned_to": "Cashier", "site_id": siteID, "serial": "POS1"})

	listed := runTool(t, c, tech, "assets_list", map[string]any{"query": "pc"})
	if strings.Contains(listed, "THEIRS-PC") {
		t.Fatalf("assets_list = %s", listed)
	}
	if listed := runTool(t, c, tech, "assets_list", map[string]any{"query": "pos"}); !strings.Contains(listed, "SHOP-POS") {
		t.Fatalf("assets_list = %s", listed)
	}
	if _, err := callTool(c, tech, "assets_get", map[string]any{"asset_id": theirAsset.ID}); err == nil {
		t.Error("assets_get reached an asset of a client they aren't assigned to")
	}
	if sites := runTool(t, c, tech, "assets_list_sites", map[string]any{"client_id": mine.ID}); !strings.Contains(sites, `"assets":1`) {
		t.Fatalf("assets_list_sites = %s", sites)
	}
	if _, err := callTool(c, tech, "assets_list_sites", map[string]any{"client_id": theirs.ID}); err == nil {
		t.Error("assets_list_sites listed sites of a client they aren't assigned to")
	}

	c.ActingAs(tech).Get("/assets/" + itoa(theirAsset.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID) + "/assets").AssertNotFound()
	index := tests.Page(c.ActingAs(tech).Get("/assets"), "Assets/Index")
	if strings.Contains(index.Body, "THEIRS-PC") || !strings.Contains(index.Body, "SHOP-POS") {
		t.Fatalf("the index showed %s", index.Body)
	}
	c.ActingAs(tech).PostJSON("/assets/imports", map[string]any{"client_id": theirs.ID, "csv": "Name\nX\n"}).AssertInvalid("client_id")
}
