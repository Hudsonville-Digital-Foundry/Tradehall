package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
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
	"tradehall/modules/contracts"
	"tradehall/modules/shopify"
	"tradehall/modules/websites"
	"tradehall/tests"
)

const shopSecret = "shpss_test"

var shopifyDecember = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// fakeShopify answers the token and Admin API requests for tcb.myshopify.com. Its November has two
// days: one where $200 of $1,000 in sales had no cost, and one fully costed.
type fakeShopify struct {
	mu       sync.Mutex
	token    string
	refresh  string
	issued   int
	queries  []string
	rows     []map[string]any
	rejected bool
	noPCD    bool
}

func newFakeShopify(c *laraveltest.Client) *fakeShopify {
	f := &fakeShopify{rows: []map[string]any{
		{"day": "2026-11-03", "orders": "4", "net_sales": "1000.00", "net_sales_with_cost_recorded": "800.00", "net_sales_without_cost_recorded": "200.00", "cost_of_goods_sold": "500.00", "gross_profit": "300.00"},
		{"day": "2026-11-20", "orders": "2", "net_sales": "500.00", "net_sales_with_cost_recorded": "500.00", "net_sales_without_cost_recorded": "0.00", "cost_of_goods_sold": "250.00", "gross_profit": "250.00"},
	}}
	httpclienttest.New(c).PreventStrayRequests().Respond("tcb.myshopify.com/*", httpclienttest.AnswerFunc(f.answer))

	return f
}

var sinceUntil = regexp.MustCompile(`SINCE (\d{4}-\d{2}-\d{2}) UNTIL (\d{4}-\d{2}-\d{2})`)

func (f *fakeShopify) answer(req *httpclienttest.Request) httpclienttest.Answer {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := strings.SplitN(strings.TrimPrefix(req.URL, "https://tcb.myshopify.com"), "?", 2)[0]
	switch path {
	case "/admin/oauth/access_token":
		form, _ := url.ParseQuery(string(req.Body))
		if form.Get("client_id") != "cid" || form.Get("client_secret") != shopSecret {
			return httpclienttest.JSON(map[string]any{"error": "invalid_client"}).WithStatus(http.StatusUnauthorized)
		}
		switch {
		case form.Get("code") == "good" && form.Get("expiring") == "1":
		case form.Get("grant_type") == "refresh_token" && form.Get("refresh_token") == f.refresh:
		default:
			return httpclienttest.JSON(map[string]any{"error": "invalid_request", "error_description": "That code was used."}).WithStatus(http.StatusBadRequest)
		}
		f.issued++
		f.token, f.refresh = "tok"+itoa(int64(f.issued)), "ref"+itoa(int64(f.issued))
		return httpclienttest.JSON(map[string]any{
			"access_token": f.token, "scope": "read_reports", "expires_in": 3600, "refresh_token": f.refresh, "refresh_token_expires_in": 7776000,
		})
	case "/admin/api/" + shopify.APIVersion + "/graphql.json":
		if f.rejected || req.Header.Get("X-Shopify-Access-Token") != f.token {
			return httpclienttest.JSON(map[string]any{"errors": "[API] Invalid API key or access token"}).WithStatus(http.StatusUnauthorized)
		}
		if f.noPCD {
			return httpclienttest.JSON(map[string]any{"errors": []map[string]any{{"message": "Access denied for shopifyqlQuery field. Required access: `read_reports` access scope. Also: Level 2 access to Customer data including name, address, phone, and email fields. Please refer to protected customer data [requirements](https://shopify.dev/docs/apps/launch/protected-customer-data)."}}})
		}
		var body struct {
			Variables struct {
				Query string `json:"query"`
			} `json:"variables"`
		}
		_ = json.Unmarshal(req.Body, &body)
		f.queries = append(f.queries, body.Variables.Query)
		rows := []map[string]any{}
		if match := sinceUntil.FindStringSubmatch(body.Variables.Query); match != nil {
			for _, row := range f.rows {
				if day := row["day"].(string); day >= match[1] && day <= match[2] {
					rows = append(rows, row)
				}
			}
		}
		return httpclienttest.JSON(map[string]any{"data": map[string]any{
			"shop":           map[string]any{"name": "TCB", "currencyCode": "USD", "ianaTimezone": "America/Detroit"},
			"shopifyqlQuery": map[string]any{"tableData": map[string]any{"rows": rows}, "parseErrors": []string{}},
		}})
	}

	return httpclienttest.JSON(map[string]any{"errors": "Not Found"}).WithStatus(http.StatusNotFound)
}

func signShopify(query url.Values) url.Values {
	keys := []string{}
	for key := range query {
		keys = append(keys, key)
	}
	parts := []string{}
	for _, key := range sortedKeys(keys) {
		parts = append(parts, key+"="+query.Get(key))
	}
	mac := hmac.New(sha256.New, []byte(shopSecret))
	mac.Write([]byte(strings.Join(parts, "&")))
	query.Set("hmac", hex.EncodeToString(mac.Sum(nil)))

	return query
}

func sortedKeys(keys []string) []string {
	for i := range keys {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}

	return keys
}

// connectedStore adds TCB's store with a 2% share from November and connects its app the way
// Shopify does: staff start at Connect, and Shopify sends the code to the callback.
func connectedStore(t *testing.T, c *laraveltest.Client) (*fakeShopify, shopify.Store, websites.Website, *models.Client) {
	t.Helper()
	c.TravelTo(shopifyDecember)
	fake := newFakeShopify(c)
	client := tests.Client(c)
	website := addWebsite(t, c, tests.Owner(c), client, map[string]any{"url": "https://tcb.example", "monitored": false})
	c.ActingAs(tests.Owner(c)).PostJSON("/shopify", map[string]any{
		"client_id": client.ID, "website_id": website.ID, "name": "TCB", "shop": "https://TCB.myshopify.com/admin",
		"app_client_id": "cid", "app_secret": shopSecret, "share_percent": "2", "share_starts_on": "2026-11-01",
	}).AssertRedirectContains("/shopify/")
	store, err := model.Query[shopify.Store]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if store.Shop != "tcb.myshopify.com" || store.AppSecret == shopSecret || store.Connected() {
		t.Fatalf("saved %+v", store)
	}

	res := c.ActingAs(tests.Owner(c)).Get("/shopify/" + itoa(store.ID) + "/connect")
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil || location.Host != "tcb.myshopify.com" || location.Path != "/admin/oauth/authorize" {
		t.Fatalf("connect sent staff to %q", res.Header.Get("Location"))
	}
	if location.Query().Get("scope") != "read_reports" || !strings.HasSuffix(location.Query().Get("redirect_uri"), shopify.CallbackPath) {
		t.Fatalf("the authorize link asked for %v", location.Query())
	}

	answer := signShopify(url.Values{
		"code": {"good"}, "shop": {"tcb.myshopify.com"}, "state": {location.Query().Get("state")}, "timestamp": {"1796212800"},
	})
	if body := c.Get(shopify.CallbackPath + "?" + answer.Encode()).Body; !strings.Contains(body, "Connected") {
		t.Fatalf("the callback answered %s", body)
	}
	if store, err = model.Find[shopify.Store](c.Context(), store.ID); err != nil {
		t.Fatal(err)
	}
	if !store.Connected() || store.TokenExpiresAt == nil || store.Currency == nil || *store.Currency != "USD" {
		t.Fatalf("after connecting the store is %+v", store)
	}

	return fake, store, website, client
}

func TestConnectingAShopifyStoreReadsItsSales(t *testing.T) {
	c := tests.New(t)
	fake, store, website, client := connectedStore(t, c)
	c.AssertDatabaseCount("shopify_sales_days", 2)
	if !strings.Contains(fake.queries[0], "FROM sales SHOW orders, net_sales") || strings.Contains(fake.queries[0], "is_pos_sale") {
		t.Fatalf("the first read asked %q", fake.queries[0])
	}

	res := tests.Page(c.ActingAs(tests.StaffWith(c, websites.ViewPermission)).Get("/websites/"+itoa(website.ID)), "Websites/Show")
	var sales map[string]any
	for _, panel := range res.Prop[[]map[string]any]("panels") {
		if panel["key"] == "shopify.sales" {
			sales = panel["data"].(map[string]any)
		}
	}
	if sales == nil || !strings.Contains(res.Body, "$1,500.00") || !strings.Contains(res.Body, "Sales without a cost") {
		t.Fatalf("the website page showed %v", sales)
	}

	tests.Page(c.ActingAs(tests.Owner(c)).Get("/shopify/"+itoa(store.ID)), "Shopify/Show")
	tests.Page(c.ActingAs(tests.Owner(c)).Get("/shopify"), "Shopify/Index")
	c.ActingAs(tests.ContactOf(c, client)).Get("/shopify/" + itoa(store.ID)).AssertStatus(http.StatusForbidden)

	forged := url.Values{"code": {"good"}, "shop": {"tcb.myshopify.com"}, "state": {"nope"}, "hmac": {"00"}}
	if body := c.Get(shopify.CallbackPath + "?" + forged.Encode()).Body; strings.Contains(body, "<h1>Connected") {
		t.Fatal("a forged callback connected the store")
	}
	unsigned := url.Values{"shop": {"tcb.myshopify.com"}, "timestamp": {"1"}, "hmac": {"00"}}
	if body := c.Get(shopify.LaunchPath + "?" + unsigned.Encode()).Body; !strings.Contains(body, "wasn't signed") {
		t.Fatalf("an unsigned launch answered %s", body)
	}
	c.Get(shopify.LaunchPath + "?" + signShopify(url.Values{"shop": {"tcb.myshopify.com"}, "timestamp": {"1"}}).Encode()).
		AssertRedirect("/shopify/" + itoa(store.ID))
}

func TestAMonthsShareIsReviewedBeforeItIsBilled(t *testing.T) {
	c := tests.New(t)
	_, store, website, client := connectedStore(t, c)

	drafted, err := shopify.DueShares(c.Context())
	if err != nil || drafted != 1 {
		t.Fatalf("drafted %d shares, err %v", drafted, err)
	}
	share, err := model.Query[shopify.Share]().WhereEq("store_id", store.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if share.Month != "2026-11" || share.Status != shopify.Draft || !share.GrossProfit.Equal(numeric.FromInt(550)) ||
		!share.Amount.Equal(numeric.FromInt(11)) || !share.NetSalesUncosted.Equal(numeric.FromInt(200)) {
		t.Fatalf("the November share is %+v", share)
	}
	c.AssertDatabaseCount("billable_items", 0)

	portal := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites"), "Websites/Portal")
	if strings.Contains(portal.Body, "Revenue share") || !strings.Contains(portal.Body, "Net sales") {
		t.Fatal("the portal showed a draft share, or no sales")
	}

	signedShareContract(t, c, store, client, true)
	tests.Page(c.ActingAs(tests.Owner(c)).Get("/shopify"), "Shopify/Index")
	c.ActingAs(tests.Owner(c)).PutJSON("/shopify/shares/"+itoa(share.ID), map[string]any{"status": "approved"}).AssertRedirect("/shopify")
	item, err := model.Query[models.BillableItem]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil || item.Source != "shopify" || !item.UnitPrice.Equal(numeric.FromInt(11)) || item.BilledAt != nil ||
		!strings.Contains(item.Description, "Revenue share, November 2026: 2% of 550") {
		t.Fatalf("billed %+v, %v", item, err)
	}
	c.AssertDatabaseHas("shopify_shares", db.Values{"id": share.ID, "status": "approved"})
	c.ActingAs(tests.Owner(c)).PutJSON("/shopify/shares/"+itoa(share.ID), map[string]any{"status": "approved"}).AssertInvalid("status")
	c.AssertDatabaseCount("billable_items", 1)

	if _, err := callTool(c, tests.Owner(c), "shopify_calculate_share", map[string]any{"store_id": store.ID, "month": "2026-11"}); err == nil ||
		!strings.Contains(err.Error(), "already approved") {
		t.Fatalf("recalculating an approved share answered %v", err)
	}
	portal = tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/websites"), "Websites/Portal")
	if !strings.Contains(portal.Body, "Revenue share, November 2026") || !strings.Contains(portal.Body, "$11.00") {
		t.Fatal("the portal didn't show the approved share")
	}
	_ = website
}

func TestSharesNeverBillALoss(t *testing.T) {
	c := tests.New(t)
	fake, store, _, client := connectedStore(t, c)
	fake.mu.Lock()
	fake.rows = []map[string]any{{"day": "2026-10-10", "orders": "1", "net_sales": "100.00", "net_sales_with_cost_recorded": "100.00",
		"net_sales_without_cost_recorded": "0", "cost_of_goods_sold": "180.00", "gross_profit": "-80.00"}}
	fake.mu.Unlock()
	if _, err := callTool(c, tests.Owner(c), "shopify_update", map[string]any{"store_id": store.ID, "share_starts_on": "2026-10-01", "exclude_pos": true}); err != nil {
		t.Fatal(err)
	}

	result, err := callTool(c, tests.Owner(c), "shopify_calculate_share", map[string]any{"store_id": store.ID, "month": "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	share := result.(map[string]any)["share"].(shopify.Share)
	if !share.GrossProfit.Equal(numeric.FromInt(-80)) || share.Amount.Sign() != 0 {
		t.Fatalf("the October share is %+v", share)
	}
	if last := fake.queries[len(fake.queries)-1]; !strings.Contains(last, "WHERE is_pos_sale = false") || !strings.Contains(last, "SINCE 2026-10-01 UNTIL 2026-10-31") {
		t.Fatalf("the read asked %q", last)
	}
	signedShareContract(t, c, store, client, true)
	approved, err := callTool(c, tests.Owner(c), "shopify_approve_share", map[string]any{"share_id": share.ID})
	if err != nil || approved.(map[string]any)["billed_on_next_invoice"] != false {
		t.Fatalf("approving a loss answered %v, %v", approved, err)
	}
	c.AssertDatabaseCount("billable_items", 0)
}

func TestAnExpiredShopifyTokenIsRefreshed(t *testing.T) {
	c := tests.New(t)
	fake, store, _, _ := connectedStore(t, c)
	c.TravelTo(shopifyDecember.Add(2 * time.Hour))

	if _, err := callTool(c, tests.Owner(c), "shopify_sync", map[string]any{"store_id": store.ID, "days": 3}); err != nil {
		t.Fatal(err)
	}
	if fake.issued != 2 || fake.token != "tok2" {
		t.Fatalf("issued %d tokens, the last %s", fake.issued, fake.token)
	}

	fake.mu.Lock()
	fake.rejected = true
	fake.mu.Unlock()
	if _, err := callTool(c, tests.Owner(c), "shopify_sync", map[string]any{"store_id": store.ID}); err == nil || !strings.Contains(err.Error(), "Connect it again") {
		t.Fatalf("a revoked token answered %v", err)
	}
	c.AssertDatabaseHas("shopify_stores", db.Values{"id": store.ID})
	current, _ := model.Find[shopify.Store](c.Context(), store.ID)
	if current.LastError == nil {
		t.Fatal("the failure wasn't kept on the store")
	}
}

func TestShopifyChecksTheStoreDomain(t *testing.T) {
	for input, want := range map[string]string{
		"tcb.myshopify.com":                 "tcb.myshopify.com",
		"https://TCB.myshopify.com/admin/x": "tcb.myshopify.com",
		"tcb.com":                           "",
		"evil.com/.myshopify.com":           "",
		"tcb.myshopify.com.evil.com":        "",
	} {
		if got := shopify.NormalizeShop(input); got != want {
			t.Errorf("NormalizeShop(%q) = %q, want %q", input, got, want)
		}
	}
	query := signShopify(url.Values{"shop": {"tcb.myshopify.com"}, "timestamp": {"1"}})
	if !shopify.Signed(query, shopSecret) || shopify.Signed(query, "other") {
		t.Fatal("Signed didn't check the secret")
	}
}

func TestAStoreWithoutCustomerDataAccessSaysHowToGrantIt(t *testing.T) {
	c := tests.New(t)
	fake, store, _, _ := connectedStore(t, c)
	fake.mu.Lock()
	fake.noPCD = true
	fake.mu.Unlock()

	_, err := callTool(c, tests.Owner(c), "shopify_sync", map[string]any{"store_id": store.ID})
	if err == nil || !strings.Contains(err.Error(), "Protected customer data access > Manage") {
		t.Fatalf("the read answered %v", err)
	}
}

// signedShareContract links a revenue share contract to the store, signed by the client's contact
// unless sign is false.
func signedShareContract(t *testing.T, c *laraveltest.Client, store shopify.Store, client *models.Client, sign bool) contracts.Contract {
	t.Helper()
	contract, err := contracts.CreateDraft(c.Context(), client.ID, "Online Sales Profit Share Agreement", "TCB pays 2% of gross profit.")
	if err != nil {
		t.Fatal(err)
	}
	if err := contracts.Send(c.Context(), &contract, tests.Owner(c), false); err != nil {
		t.Fatal(err)
	}
	if sign {
		if err := contracts.Sign(c.Context(), &contract, contracts.Signature{User: tests.ContactOf(c, client), Name: "Todd N", IP: "127.0.0.1"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := callTool(c, tests.Owner(c), "shopify_update", map[string]any{"store_id": store.ID, "contract_id": contract.ID}); err != nil {
		t.Fatal(err)
	}

	return contract
}

func TestAShareIsBilledOnlyUnderASignedContract(t *testing.T) {
	c := tests.New(t)
	_, store, _, client := connectedStore(t, c)
	result, err := callTool(c, tests.Owner(c), "shopify_calculate_share", map[string]any{"store_id": store.ID, "month": "2026-11"})
	if err != nil {
		t.Fatal(err)
	}
	share := result.(map[string]any)["share"].(shopify.Share)

	if _, err := callTool(c, tests.Owner(c), "shopify_approve_share", map[string]any{"share_id": share.ID}); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Fatalf("approving without a contract answered %v", err)
	}
	signedShareContract(t, c, store, client, false)
	c.ActingAs(tests.Owner(c)).PutJSON("/shopify/shares/"+itoa(share.ID), map[string]any{"status": "approved"}).AssertInvalid("status")
	c.AssertDatabaseCount("billable_items", 0)

	if _, err := callTool(c, tests.Owner(c), "shopify_update", map[string]any{"store_id": store.ID, "contract_id": 999}); err == nil {
		t.Fatal("linked a contract that doesn't exist")
	}
}
