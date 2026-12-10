package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	lmail "go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/websites"
	"tradehall/tests"
)

func addWebsite(t *testing.T, c *laraveltest.Client, user *models.User, client *models.Client, values map[string]any) websites.Website {
	t.Helper()
	body := map[string]any{"client_id": client.ID, "name": "Main site", "url": "http://shop.example", "monitored": true, "portal_visible": true}
	for key, value := range values {
		body[key] = value
	}
	c.ActingAs(user).PostJSON("/websites", body).AssertRedirectContains("/websites/")
	website, err := model.Query[websites.Website]().WhereEq("client_id", client.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return website
}

func checkWebsite(t *testing.T, c *laraveltest.Client, website websites.Website) websites.Website {
	t.Helper()
	current, err := model.Find[websites.Website](c.Context(), website.ID)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := websites.Check(c.Context(), current)
	if err != nil {
		t.Fatal(err)
	}

	return checked
}

func TestWebsitesNeedTheirPermissions(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)

	c.Get("/websites").AssertRedirect("/login")
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/websites").AssertForbidden()
	c.ActingAs(tests.ContactOf(c, client)).Get("/websites").AssertForbidden()
	viewer := tests.StaffWith(c, websites.ViewPermission)
	c.ActingAs(viewer).Get("/websites/create").AssertForbidden()
	c.ActingAs(viewer).PostJSON("/websites", map[string]any{
		"client_id": client.ID, "name": "Main site", "url": "https://shop.example", "monitored": true,
	}).AssertForbidden()
	c.AssertDatabaseCount("websites", 0)

	tests.Page(c.ActingAs(viewer).Get("/websites"), "Websites/Index")
	tests.Page(c.ActingAs(viewer).Get("/clients/"+itoa(client.ID)+"/websites"), "Websites/ClientTab")
	tests.Page(c.ActingAs(tests.Owner(c)).Get("/websites/create"), "Websites/Form")
}

func TestAddingAWebsiteChecksItsAddress(t *testing.T) {
	c := tests.New(t)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	owner := tests.Owner(c)
	client := tests.Client(c)

	c.ActingAs(owner).PostJSON("/websites", map[string]any{
		"client_id": client.ID, "name": "Main site", "url": "not a site", "monitored": true,
	}).AssertInvalid("url")
	c.ActingAs(owner).PostJSON("/websites", map[string]any{"client_id": client.ID, "url": "shop.example"}).AssertInvalid("name")

	website := addWebsite(t, c, owner, client, map[string]any{
		"url": "  shop.example ", "host": "Cloudflare Pages", "stack": "Astro", "notes": " ",
	})
	if website.URL != "https://shop.example" || website.Status != websites.Unknown || website.Notes != nil || *website.Host != "Cloudflare Pages" {
		t.Fatalf("website = %+v", website)
	}
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "websites.website_added" })

	res := tests.Page(c.ActingAs(owner).Get("/websites/"+itoa(website.ID)), "Websites/Show")
	if res.Prop[map[string]any]("website")["url"] != "https://shop.example" {
		t.Fatal("show page lacks the website")
	}
	tests.Page(c.ActingAs(owner).Get("/websites/"+itoa(website.ID)+"/edit"), "Websites/Form")

	c.ActingAs(owner).PutJSON("/websites/"+itoa(website.ID), map[string]any{
		"client_id": client.ID, "name": "Shop", "url": "https://shop.example", "monitored": false, "portal_visible": false,
	}).AssertRedirect("/websites/" + itoa(website.ID))
	c.AssertDatabaseHas("websites", db.Values{"id": website.ID, "name": "Shop", "status": "paused", "portal_visible": false})

	c.ActingAs(owner).Delete("/websites/" + itoa(website.ID)).AssertRedirect("/websites")
	c.AssertDatabaseCount("websites", 0)
}

func TestAWebsiteIsDownAfterTwoFailedChecksAndStaffHearOnce(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	owner := tests.Owner(c)
	client := tests.Client(c)
	answers := httpclienttest.NewSequence(
		httpclienttest.Text("<h1>Welcome</h1>"),
		httpclienttest.Status(502),
		httpclienttest.FailedConnection(),
		httpclienttest.Status(503),
		httpclienttest.Text("<h1>Welcome</h1>"),
	)
	httpclienttest.New(c).PreventStrayRequests().Respond("shop.example*", answers)
	website := addWebsite(t, c, owner, client, map[string]any{"expected_text": "Welcome"})

	if checked := checkWebsite(t, c, website); checked.Status != websites.Up || checked.LastStatusCode == nil || *checked.LastStatusCode != 200 {
		t.Fatalf("first check = %+v", checked)
	}
	// One failure is a blip.
	if checked := checkWebsite(t, c, website); checked.Status != websites.Up || checked.Failures != 1 || checked.LastError == nil {
		t.Fatalf("second check = %+v", checked)
	}
	mail.AssertQueuedTimes[websites.AlertMail](0)

	c.Travel(5 * time.Minute)
	down := checkWebsite(t, c, website)
	if down.Status != websites.Down || down.DownSince == nil || !strings.HasPrefix(*down.LastError, "Couldn't connect") {
		t.Fatalf("third check = %+v", down)
	}
	c.AssertDatabaseHas("website_outages", db.Values{"website_id": website.ID, "ended_at": nil})
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "websites.website_down" })
	mail.AssertQueued(func(m websites.AlertMail, queued lmail.QueuedEmail) bool {
		return queued.HasTo(owner.Email) && m.Subject == "Main site is down"
	})
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "module": "websites"})

	// Still down: no second alert.
	c.Travel(5 * time.Minute)
	checkWebsite(t, c, website)
	mail.AssertQueuedTimes[websites.AlertMail](1)

	c.Travel(20 * time.Minute)
	up := checkWebsite(t, c, website)
	if up.Status != websites.Up || up.DownSince != nil || up.Failures != 0 {
		t.Fatalf("recovered check = %+v", up)
	}
	c.AssertDatabaseMissing("website_outages", db.Values{"website_id": website.ID, "ended_at": nil})
	events.AssertDispatched(func(e catalog.Event) bool {
		return e.Key == "websites.website_up" && e.Data["downtime_minutes"] == 25
	})
	mail.AssertQueued(func(m websites.AlertMail, _ lmail.QueuedEmail) bool { return m.Subject == "Main site is back up" })

	res := tests.Page(c.ActingAs(owner).Get("/websites/"+itoa(website.ID)), "Websites/Show")
	if uptime, _ := res.Prop[map[string]any]("website")["uptime_30d"].(float64); uptime <= 0 || uptime >= 100 {
		t.Errorf("uptime = %v, want between 0 and 100", res.Prop[map[string]any]("website")["uptime_30d"])
	}
}

func TestAPageWithoutTheExpectedTextFails(t *testing.T) {
	c := tests.New(t)
	httpclienttest.New(c).PreventStrayRequests().Respond("shop.example*", httpclienttest.Text("Error establishing a database connection"))
	website := addWebsite(t, c, tests.Owner(c), tests.Client(c), map[string]any{"expected_text": "Add to cart"})

	checked := checkWebsite(t, c, website)
	if checked.Failures != 1 || checked.LastError == nil || !strings.Contains(*checked.LastError, "Add to cart") {
		t.Fatalf("check = %+v", checked)
	}
}

func TestCheckingReadsTheCertificate(t *testing.T) {
	c := tests.New(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(server.Close)
	address, _ := url.Parse(server.URL)
	httpclienttest.New(c).PreventStrayRequests().Respond(address.Host+"*", httpclienttest.Text("ok"))
	website := addWebsite(t, c, tests.Owner(c), tests.Client(c), map[string]any{"url": server.URL})

	checked := checkWebsite(t, c, website)
	if checked.CertExpiresAt == nil || !checked.CertExpiresAt.Equal(server.Certificate().NotAfter.UTC()) {
		t.Fatalf("cert expires = %v, want %v", checked.CertExpiresAt, server.Certificate().NotAfter)
	}
	if checked.CertError == nil || *checked.CertError != "The certificate isn't from a trusted authority." {
		t.Fatalf("cert error = %v", checked.CertError)
	}
}

func TestCertificateRemindersFireOncePerThreshold(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	website := addWebsite(t, c, tests.Owner(c), tests.Client(c), map[string]any{"url": "https://shop.example"})
	now := date.Now(c.Context())
	record := func(expires time.Time) websites.Website {
		t.Helper()
		current, err := model.Find[websites.Website](c.Context(), website.ID)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := websites.Record(c.Context(), current, websites.Result{StatusCode: 200, Cert: &websites.Certificate{ExpiresAt: expires, Issuer: "Let's Encrypt"}})
		if err != nil {
			t.Fatal(err)
		}

		return saved
	}
	reminders := func() int {
		n := 0
		for _, e := range events.Dispatched[catalog.Event]() {
			if e.Key == "websites.certificate_expiring" {
				n++
			}
		}

		return n
	}

	record(now.Add(60 * 24 * time.Hour))
	if reminders() != 0 {
		t.Fatal("a certificate 60 days out shouldn't remind")
	}
	expires := now.Add(5*24*time.Hour + time.Hour)
	record(expires)
	record(expires)
	if reminders() != 1 {
		t.Fatalf("reminders = %d, want the 7 day one once", reminders())
	}
	events.AssertDispatched(func(e catalog.Event) bool {
		return e.Key == "websites.certificate_expiring" && e.Data["threshold"] == 7
	})
	mail.AssertQueued(func(m websites.AlertMail, _ lmail.QueuedEmail) bool {
		return m.Subject == "Certificate for Main site expires in 5 days"
	})

	// A renewed certificate starts over; an expired one reminds once more.
	record(now.Add(90 * 24 * time.Hour))
	record(now.Add(-time.Hour))
	if reminders() != 2 {
		t.Fatalf("reminders = %d, want one more for the expired certificate", reminders())
	}
}

func TestClientsSeeTheirVisibleWebsitesInThePortal(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	other := tests.Client(c)
	shown := addWebsite(t, c, owner, client, map[string]any{"name": "Shop", "notes": "Hosting login in 1Password."})
	addWebsite(t, c, owner, client, map[string]any{"name": "Staging", "portal_visible": false})
	addWebsite(t, c, owner, other, map[string]any{"name": "Other shop"})

	res := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites"), "Websites/Portal")
	rows := res.Prop[[]any]("websites")
	if len(rows) != 1 || rows[0].(map[string]any)["id"] != float64(shown.ID) {
		t.Fatalf("portal websites = %v", rows)
	}
	if _, leaked := rows[0].(map[string]any)["notes"]; leaked {
		t.Fatal("staff notes reached the portal")
	}
	c.ActingAs(owner).Get("/portal/websites").AssertNotFound()
}

func TestWebsitesFollowAssignedClients(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, websites.ViewPermission, websites.ManagePermission)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	myWebsite := addWebsite(t, c, owner, mine, map[string]any{"name": "Mine"})
	theirWebsite := addWebsite(t, c, owner, theirs, map[string]any{"name": "Theirs"})

	c.ActingAs(tech).Get("/websites").AssertProp("websites.0.id", float64(myWebsite.ID)).AssertPropMissing("websites.1")
	c.ActingAs(tech).Get("/websites/" + itoa(theirWebsite.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID) + "/websites").AssertNotFound()
	c.ActingAs(tech).PostJSON("/websites", map[string]any{
		"client_id": theirs.ID, "name": "Sneaky", "url": "https://sneaky.example", "monitored": true,
	}).AssertInvalid("client_id")
	c.ActingAs(tech).Get("/search?q=Theirs").AssertJSONPath("results", []any{})

	listed := runTool(t, c, tech, "websites_list", map[string]any{})
	if !strings.Contains(listed, `"Mine"`) || strings.Contains(listed, `"Theirs"`) {
		t.Fatalf("websites_list = %s", listed)
	}
	if _, err := callTool(c, tech, "websites_get", map[string]any{"website_id": theirWebsite.ID}); err == nil {
		t.Error("websites_get reached a website of a client they aren't assigned to")
	}
	if _, err := callTool(c, tech, "websites_create", map[string]any{"client_id": theirs.ID, "name": "X", "url": "https://x.example"}); err == nil {
		t.Error("websites_create added a website for a client they aren't assigned to")
	}
}

func TestWebsiteToolsAddChangeAndCheck(t *testing.T) {
	c := tests.New(t)
	httpclienttest.New(c).PreventStrayRequests().Respond("blog.example*", httpclienttest.Text("hello"))
	owner := tests.Owner(c)
	client := tests.Client(c)

	if _, err := callTool(c, owner, "websites_create", map[string]any{"client_id": client.ID, "name": "Blog", "url": "ftp://blog.example"}); err == nil {
		t.Fatal("websites_create took an ftp address")
	}
	created := runTool(t, c, owner, "websites_create", map[string]any{
		"client_id": client.ID, "name": "Blog", "url": "http://blog.example", "stack": "WordPress",
	})
	if !strings.Contains(created, `"stack":"WordPress"`) || !strings.Contains(created, `"monitored":true`) {
		t.Fatalf("websites_create = %s", created)
	}
	website, err := model.Query[websites.Website]().WhereEq("name", "Blog").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	runTool(t, c, owner, "websites_update", map[string]any{"website_id": website.ID, "host": "SiteGround", "portal_visible": false})
	c.AssertDatabaseHas("websites", db.Values{"id": website.ID, "host": "SiteGround", "stack": "WordPress", "portal_visible": false})

	checked := runTool(t, c, owner, "websites_check", map[string]any{"website_id": website.ID})
	if !strings.Contains(checked, `"status":"up"`) {
		t.Fatalf("websites_check = %s", checked)
	}
	c.ActingAs(owner).From("/websites/"+itoa(website.ID)).Post("/websites/"+itoa(website.ID)+"/checks", nil).
		AssertFlash("toast", "Checked. It's up.")
}

// callTool calls a tool as user and returns its result or error.
func callTool(c *laraveltest.Client, user *models.User, name string, arguments map[string]any) (any, error) {
	encoded, err := json.Marshal(arguments)
	if err != nil {
		return nil, err
	}

	return core.RegistryFrom(c.Context()).Call(c.Context(), user, name, tools.Invocation{Arguments: jsontext.Value(encoded)})
}

func TestUptimeCountsOnlyTimeDown(t *testing.T) {
	now := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	since := now.AddDate(0, 0, -30)
	website := websites.Website{CreatedAt: since.AddDate(0, -1, 0)}
	ended := since.Add(3 * time.Hour)
	outages := []websites.Outage{
		{StartedAt: since.Add(-time.Hour), EndedAt: &ended},
		{StartedAt: now.Add(-3 * time.Hour)},
	}

	uptime, ok := websites.Uptime(website, outages, since, now)
	want := 100 * (1 - 6.0/(30*24))
	if !ok || uptime < want-0.0001 || uptime > want+0.0001 {
		t.Fatalf("uptime = %v, want %v", uptime, want)
	}
}

func TestCheckAllChecksEveryMonitoredWebsite(t *testing.T) {
	c := tests.New(t)
	httpclienttest.New(c).PreventStrayRequests().
		Respond("up.example*", httpclienttest.Text("ok")).
		Respond("broken.example*", httpclienttest.Status(500))
	owner := tests.Owner(c)
	client := tests.Client(c)
	for _, address := range []string{"http://up.example", "http://broken.example", "http://up.example/blog"} {
		addWebsite(t, c, owner, client, map[string]any{"url": address})
	}
	addWebsite(t, c, owner, client, map[string]any{"url": "http://paused.example", "monitored": false})

	for range 2 {
		if _, _, err := websites.CheckAll(c.Context()); err != nil {
			t.Fatal(err)
		}
	}
	checked, down, err := websites.CheckAll(c.Context())
	if err != nil || checked != 3 || down != 1 {
		t.Fatalf("CheckAll = %d checked, %d down, %v", checked, down, err)
	}
	c.AssertDatabaseHas("websites", db.Values{"url": "http://paused.example", "status": "paused", "last_checked_at": nil})
}

func TestChecksStayOnThePublicInternet(t *testing.T) {
	c := tests.New(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(server.Close)
	website := addWebsite(t, c, tests.Owner(c), tests.Client(c), map[string]any{"url": server.URL})

	checked := checkWebsite(t, c, website)
	if checked.LastError == nil || *checked.LastError != "Tradehall only checks websites on the public internet." {
		t.Fatalf("last error = %v", checked.LastError)
	}
}
