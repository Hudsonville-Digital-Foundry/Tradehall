package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/core/settings"
	"tradehall/modules/domains"
	"tradehall/tests"
)

const (
	ncKey = "nc-test-key-0123456789abcdef"
	ncIP  = "134.209.162.217"
)

type ncDomain struct {
	name      string
	expires   time.Time
	autoRenew bool
	premium   bool
}

// fakeNamecheap answers Namecheap's XML API for one account whose key is ncKey and whose whitelist
// holds only ncIP.
type fakeNamecheap struct {
	mu      sync.Mutex
	domains []ncDomain
	// prices are one-year renewal prices by TLD.
	prices map[string]string
	api    *httpclienttest.Fake
}

func newFakeNamecheap(c *laraveltest.Client) *fakeNamecheap {
	f := &fakeNamecheap{prices: map[string]string{"games": "21.98", "com": "15.48"}}
	f.api = httpclienttest.New(c).PreventStrayRequests().
		Respond("api.ipify.org*", httpclienttest.Text(ncIP)).
		Respond("api.namecheap.com/*", httpclienttest.AnswerFunc(f.answer))

	return f
}

func ncResponse(status, inner string) httpclienttest.Response {
	return httpclienttest.Text(`<?xml version="1.0" encoding="utf-8"?>` +
		`<ApiResponse Status="` + status + `" xmlns="http://api.namecheap.com/xml.response">` + inner + `</ApiResponse>`)
}

func ncError(number, message string) httpclienttest.Response {
	return ncResponse("ERROR", `<Errors><Error Number="`+number+`">`+message+`</Error></Errors><RequestedCommand />`)
}

func (f *fakeNamecheap) answer(req *httpclienttest.Request) httpclienttest.Answer {
	f.mu.Lock()
	defer f.mu.Unlock()

	query := url.Values{}
	if parts := strings.SplitN(req.URL, "?", 2); len(parts) == 2 {
		query, _ = url.ParseQuery(parts[1])
	}
	if query.Get("ApiKey") != ncKey {
		return ncError("1011102", "API Key is invalid or API access has not been enabled")
	}
	if query.Get("ClientIp") != ncIP {
		return ncError("1011150", "Invalid request IP: "+query.Get("ClientIp"))
	}
	switch query.Get("Command") {
	case "namecheap.domains.getList":
		rows := ""
		for i, d := range f.domains {
			rows += fmt.Sprintf(`<Domain ID="%d" Name="%s" User="michael" Created="03/14/2024" Expires="%s" IsExpired="false" IsLocked="false" AutoRenew="%t" WhoisGuard="ENABLED" IsPremium="%t" IsOurDNS="false"/>`,
				i+1, d.name, d.expires.Format("01/02/2006"), d.autoRenew, d.premium)
		}
		return ncResponse("OK", fmt.Sprintf(`<Errors /><RequestedCommand>namecheap.domains.getList</RequestedCommand>`+
			`<CommandResponse Type="namecheap.domains.getList"><DomainGetListResult>%s</DomainGetListResult>`+
			`<Paging><TotalItems>%d</TotalItems><CurrentPage>1</CurrentPage><PageSize>100</PageSize></Paging></CommandResponse>`, rows, len(f.domains)))
	case "namecheap.users.getPricing":
		tld := query.Get("ProductName")
		price, ok := f.prices[tld]
		products := ""
		if ok {
			products = fmt.Sprintf(`<Product Name="%s">`+
				`<Price Duration="1" DurationType="YEAR" Price="%s" PricingType="MULTIPLE" AdditionalCost="0.20" RegularPrice="25.98" YourPrice="%s" CouponPrice="" Currency="USD" />`+
				`<Price Duration="2" DurationType="YEAR" Price="40.00" RegularPrice="50.00" YourPrice="40.00" CouponPrice="" Currency="USD" />`+
				`</Product>`, tld, price, price)
		}
		return ncResponse("OK", `<Errors /><CommandResponse Type="namecheap.users.getPricing"><UserGetPricingResult>`+
			`<ProductType Name="domains"><ProductCategory Name="renew">`+products+`</ProductCategory></ProductType>`+
			`</UserGetPricingResult></CommandResponse>`)
	}

	return ncError("1010101", "Unknown command")
}

func (f *fakeNamecheap) set(change func(f *fakeNamecheap)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func connectNamecheap(t *testing.T, c *laraveltest.Client) {
	t.Helper()
	connectIntegration(c, tests.Owner(c), "namecheap", map[string]string{"username": "michael", "api_key": ncKey}).
		AssertRedirect("/settings/integrations")
}

func TestConnectingNamecheapChecksTheKeyAndWhitelist(t *testing.T) {
	c := tests.New(t)
	nc := newFakeNamecheap(c)
	expires := time.Now().AddDate(0, 3, 0)
	nc.set(func(f *fakeNamecheap) {
		f.domains = []ncDomain{{name: "tcb.games", expires: expires, autoRenew: true}, {name: "tcb-games.com", expires: expires}}
	})
	owner := tests.Owner(c)

	connectIntegration(c, tests.StaffWith(c, domains.ViewPermission), "namecheap", map[string]string{"username": "michael", "api_key": ncKey}).AssertForbidden()
	connectIntegration(c, owner, "namecheap", map[string]string{"username": "michael", "api_key": "wrong-key-0000000000"}).AssertInvalid("namecheap.api_key")
	connectIntegration(c, owner, "namecheap", map[string]string{"username": "michael", "api_key": ncKey, "client_ip": "198.51.100.7"}).AssertInvalid("namecheap.client_ip")
	connectIntegration(c, owner, "namecheap", map[string]string{"username": "michael", "api_key": ncKey, "client_ip": "2001:db8::1"}).AssertInvalid("namecheap.client_ip")
	c.AssertDatabaseCount("namecheap_syncs", 0)

	// Left empty, the address is the one the server reaches the internet from.
	connectNamecheap(t, c)
	saved, _, err := settings.Get[map[string]any](c.Context(), "domains.namecheap")
	if err != nil {
		t.Fatal(err)
	}
	if saved["api_key"] == ncKey || saved["api_key"] == "" || saved["client_ip"] != ncIP {
		t.Fatalf("the saved connection kept %v", saved)
	}

	c.AssertDatabaseHas("namecheap_syncs", db.Values{"status": domains.Succeeded, "trigger": "connected", "found": 2, "added": 2, "priced": 2})
	games := domainNamed(t, c, "tcb.games")
	if games.Registrar != domains.Namecheap || games.ExpiresOn == nil || games.ExpiresOn.String() != expires.Format("2006-01-02") ||
		games.AutoRenew == nil || !*games.AutoRenew || games.RenewalCost == nil || !games.RenewalCost.Equal(numeric.MustParse("22.18")) ||
		games.PrivacyMode == nil || *games.PrivacyMode != "redaction" || games.ConnectionID != nil {
		t.Fatalf("tcb.games synced as %+v", games)
	}
	if com := domainNamed(t, c, "tcb-games.com"); com.AutoRenew == nil || *com.AutoRenew || !com.RenewalCost.Equal(numeric.MustParse("15.68")) {
		t.Fatalf("tcb-games.com synced as %+v", com)
	}

	page := c.ActingAs(owner).Get("/settings/integrations")
	if strings.Contains(page.Body, ncKey) {
		t.Fatal("the integrations page carried the API key")
	}
	if path := card(page, "namecheap"); path == "" || page.Prop[bool](path+".status.connected") != true {
		t.Fatal("the Namecheap card isn't connected")
	}
	domainSettings := c.ActingAs(owner).Get("/settings/domains")
	tests.Page(domainSettings, "Domains/Settings")
	if domainSettings.Prop[bool]("namecheap.connected") != true || domainSettings.Prop[int]("namecheap.domains") != 2 {
		t.Fatal("Settings > Domains didn't show the Namecheap account")
	}
}

func TestNamecheapSyncsRenewalsTransfersAndPrices(t *testing.T) {
	c := tests.New(t)
	nc := newFakeNamecheap(c)
	expires := time.Now().AddDate(0, 0, 20)
	nc.set(func(f *fakeNamecheap) {
		f.domains = []ncDomain{
			{name: "tcb.games", expires: expires, autoRenew: true},
			{name: "fancy.com", expires: expires, premium: true},
			{name: "odd.zzz", expires: expires},
			{name: "mine.games", expires: expires},
		}
	})
	connectNamecheap(t, c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	c.ActingAs(owner).PutJSON("/settings/domains", map[string]any{
		"reminder_days": []int{30}, "bill_renewals": true, "renewal_markup": "50",
	}).AssertRedirect("/settings/domains")

	games := domainNamed(t, c, "tcb.games")
	c.ActingAs(owner).PutJSON(fmt.Sprintf("/domains/%d", games.ID), map[string]any{
		"client_id": client.ID, "bill_renewals": true, "renewal_cost": games.RenewalCost.String(),
		// A synced registrar's date can't be typed over.
		"expires_on": time.Now().AddDate(5, 0, 0).Format("2006-01-02"),
	}).AssertRedirect(fmt.Sprintf("/domains/%d", games.ID))
	if after := domainNamed(t, c, "tcb.games"); after.ExpiresOn.String() != expires.Format("2006-01-02") {
		t.Fatalf("staff moved a Namecheap domain's date to %s", after.ExpiresOn)
	}
	mine := domainNamed(t, c, "mine.games")
	c.ActingAs(owner).PostJSON(fmt.Sprintf("/domains/%d/exclusion", mine.ID), nil)

	run, err := model.Query[domains.NamecheapSync]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if fancy := domainNamed(t, c, "fancy.com"); fancy.RenewalCost != nil || !strings.Contains(strings.Join(run.Warnings.V, " "), "fancy.com is a premium domain") {
		t.Fatalf("a premium domain got cost %v, warnings %v", fancy.RenewalCost, run.Warnings.V)
	}
	if !strings.Contains(strings.Join(run.Warnings.V, " "), ".zzz") {
		t.Fatalf("an unpriced TLD gave no warning: %v", run.Warnings.V)
	}

	// Namecheap renews tcb.games for a year at a new price, and fancy.com moves to another registrar.
	nc.set(func(f *fakeNamecheap) {
		f.prices["games"] = "23.98"
		f.domains = []ncDomain{
			{name: "tcb.games", expires: expires.AddDate(1, 0, 0), autoRenew: true},
			{name: "odd.zzz", expires: expires},
			{name: "mine.games", expires: expires.AddDate(1, 0, 0)},
		}
	})
	for range 2 {
		c.ActingAs(owner).PostJSON("/settings/domains/namecheap/syncs", nil).AssertRedirect("/settings/domains")
	}

	items, err := model.Query[models.BillableItem]().WhereEq("source", "domains").Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	// 23.98 + 0.20 ICANN fee, plus 50% markup.
	if len(items) != 1 || items[0].ClientID != client.ID || !items[0].UnitPrice.Equal(numeric.MustParse("36.27")) ||
		!strings.Contains(items[0].Description, "tcb.games (1 year") {
		t.Fatalf("the Namecheap renewal billed %+v", items)
	}
	if fancy := domainNamed(t, c, "fancy.com"); fancy.Registrar != domains.Elsewhere || fancy.MissingSince == nil || fancy.AutoRenew != nil {
		t.Fatalf("a domain that left Namecheap synced as %+v", fancy)
	}
	if excluded := domainNamed(t, c, "mine.games"); excluded.ExpiresOn.String() != expires.Format("2006-01-02") {
		t.Fatal("the sync updated an excluded domain")
	}

	out := runTool(t, c, owner, "domains_get_prices", map[string]any{"tlds": []string{"games", "tcb-games.com", ".zzz"}})
	if !strings.Contains(out, `"tld":"games","price":"24.18"`) || !strings.Contains(out, `"tld":"com","price":"15.68"`) ||
		!strings.Contains(out, `"not_offered":["zzz"]`) {
		t.Fatalf("domains_get_prices answered %s", out)
	}
	if out := runTool(t, c, owner, "domains_sync", map[string]any{}); !strings.Contains(out, `"queued_syncs":1`) {
		t.Fatalf("domains_sync answered %s", out)
	}
	if out := runTool(t, c, owner, "domains_list", map[string]any{"name_contains": "tcb"}); !strings.Contains(out, `"registrar":"namecheap"`) {
		t.Fatalf("domains_list answered %s", out)
	}
}

func TestNamecheapRefusalsFailTheSyncWithAWhitelistHint(t *testing.T) {
	c := tests.New(t)
	newFakeNamecheap(c)
	connectNamecheap(t, c)

	// The server moves to a new address that isn't whitelisted.
	saved, _, err := settings.Get[map[string]any](c.Context(), "domains.namecheap")
	if err != nil {
		t.Fatal(err)
	}
	saved["client_ip"] = "198.51.100.7"
	if err := settings.Put(c.Context(), "domains.namecheap", saved); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.QueueNamecheap(c.Context(), "manual", nil); err != nil {
		t.Fatal(err)
	}
	run, err := model.Query[domains.NamecheapSync]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != domains.Failed || run.Error == nil || !strings.Contains(*run.Error, "whitelist") || strings.Contains(*run.Error, ncKey) {
		t.Fatalf("the refused sync ended as %+v", run)
	}
}
