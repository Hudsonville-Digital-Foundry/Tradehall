package feature_test

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/agreements"
	"tradehall/modules/m365"
	"tradehall/tests"
)

func addTenant(t *testing.T, c *laraveltest.Client, user *models.User, client *models.Client, values map[string]any) m365.Tenant {
	t.Helper()
	body := map[string]any{"client_id": client.ID, "name": "Craft Coffee", "domain": "craftcoffee.onmicrosoft.com", "admin_access": "gdap", "portal_visible": true}
	for key, value := range values {
		body[key] = value
	}
	c.ActingAs(user).PostJSON("/m365", body).AssertRedirectContains("/m365/")
	tenant, err := model.Query[m365.Tenant]().WhereEq("client_id", client.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return tenant
}

func perUserAgreement(t *testing.T, c *laraveltest.Client, client *models.Client, lines ...agreements.LineTerms) agreements.Agreement {
	t.Helper()
	agreement, err := agreements.Start(c.Context(), client.ID, agreements.Terms{
		Name: "Essentials", Pricing: agreements.PerUser, Price: numeric.FromInt(65), Quantity: 5, StartsOn: date.Today(c.Context()), Lines: lines,
	}, tests.Owner(c))
	if err != nil {
		t.Fatal(err)
	}

	return agreement
}

func agreementNow(t *testing.T, c *laraveltest.Client, id int64) agreements.Agreement {
	t.Helper()
	agreement, err := model.Query[agreements.Agreement]().With("lines").Find(c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return agreement
}

func TestSubscriptionSeatsSetWhatTheAgreementBills(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	agreement := perUserAgreement(t, c, client, agreements.LineTerms{Description: "Exchange Online", Quantity: numeric.FromInt(1), UnitPrice: numeric.FromInt(5)})
	tenant := addTenant(t, c, owner, client, nil)

	c.ActingAs(tests.StaffWith(c, m365.ViewPermission)).PostJSON("/m365", map[string]any{"client_id": client.ID, "name": "x", "domain": "x", "admin_access": "gdap"}).AssertForbidden()

	c.ActingAs(owner).PostJSON("/m365/"+itoa(tenant.ID)+"/subscriptions", map[string]any{
		"product": "Microsoft 365 Business Premium", "sku": "SPB", "seats": 12, "assigned": 10, "term": "annual",
		"renews_on": "2027-03-01", "auto_renew": true, "cost": "22.00", "agreement_id": agreement.ID, "bills_as": "users",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))
	if got := agreementNow(t, c, agreement.ID).Quantity; got != 12 {
		t.Fatalf("the agreement bills %d users, want 12", got)
	}

	subscription, err := model.Query[m365.Subscription]().WhereEq("tenant_id", tenant.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(owner).PutJSON("/m365/"+itoa(tenant.ID)+"/subscriptions/"+itoa(subscription.ID), map[string]any{
		"product": "Microsoft 365 Business Premium", "seats": 10, "term": "annual", "agreement_id": agreement.ID, "bills_as": "users",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))
	if got := agreementNow(t, c, agreement.ID).Quantity; got != 10 {
		t.Fatalf("the agreement bills %d users after the seats dropped, want 10", got)
	}

	c.ActingAs(owner).PostJSON("/m365/"+itoa(tenant.ID)+"/subscriptions", map[string]any{
		"product": "Exchange Online Plan 1", "seats": 3, "term": "monthly", "agreement_id": agreement.ID, "bills_as": "line", "line": "exchange online",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))
	if line := agreementNow(t, c, agreement.ID).Lines[0]; !line.Quantity.Equal(numeric.FromInt(3)) {
		t.Fatalf("the add-on bills %s, want 3", line.Quantity)
	}

	show := tests.Page(c.ActingAs(owner).Get("/m365/"+itoa(tenant.ID)), "M365/Show")
	if rows := show.Prop[[]map[string]any]("tenant.subscriptions"); len(rows) != 2 || rows[0]["billing"].(map[string]any)["matches"] != true {
		t.Fatalf("the tenant page showed %v", rows)
	}
	if options := show.Prop[[]map[string]any]("agreements"); len(options) != 1 {
		t.Fatalf("the subscription form offered %v", options)
	}

	portal := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/m365"), "M365/Portal")
	if !strings.Contains(portal.Body, "Microsoft 365 Business Premium") || strings.Contains(portal.Body, "22.00") ||
		strings.Contains(portal.Body, "Essentials") || strings.Contains(portal.Body, "gdap") {
		t.Fatalf("the portal showed %s", portal.Body)
	}
	c.ActingAs(owner).Get("/search?q=craftcoffee").AssertJSONFragment(map[string]any{"kind": "Microsoft 365 tenant", "title": "Craft Coffee"})
	if dashboard := c.ActingAs(owner).Get("/"); !strings.Contains(dashboard.Body, "Microsoft 365 seats") {
		t.Fatal("the dashboard has no seat count")
	}
}

func TestSubscriptionsOnlyBillAgreementsTheyFit(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	other := tests.Client(c)
	theirs := perUserAgreement(t, c, other)
	mine := perUserAgreement(t, c, client)
	tenant := addTenant(t, c, owner, client, nil)
	path := "/m365/" + itoa(tenant.ID) + "/subscriptions"
	plan := func(values map[string]any) map[string]any {
		body := map[string]any{"product": "Business Basic", "seats": 4, "term": "monthly", "bills_as": "users", "agreement_id": mine.ID}
		for key, value := range values {
			body[key] = value
		}
		return body
	}

	c.ActingAs(owner).From("/m365").PostJSON(path, plan(map[string]any{"agreement_id": theirs.ID})).AssertInvalid("agreement_id")
	c.ActingAs(owner).From("/m365").PostJSON(path, plan(map[string]any{"bills_as": "line", "line": "Backups"})).AssertInvalid("line")
	noAgreements := tests.StaffWith(c, m365.ViewPermission, m365.ManagePermission)
	c.ActingAs(noAgreements).From("/m365").PostJSON(path, plan(nil)).AssertInvalid("agreement_id")
	c.AssertDatabaseCount("m365_subscriptions", 0)
	if got := agreementNow(t, c, mine.ID).Quantity; got != 5 {
		t.Fatalf("a refused subscription changed the agreement to %d", got)
	}

	// Without agreement rights, staff still record seats that bill nothing.
	c.ActingAs(noAgreements).PostJSON(path, plan(map[string]any{"bills_as": "none", "agreement_id": nil})).AssertRedirect("/m365/" + itoa(tenant.ID))
	c.AssertDatabaseHas("m365_subscriptions", db.Values{"tenant_id": tenant.ID, "seats": 4, "bills_as": "none", "agreement_id": nil})
}

func TestRenewalAndGDAPRemindersFireOncePerThreshold(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	today := date.Today(c.Context())
	tenant := addTenant(t, c, owner, client, map[string]any{"gdap_expires_on": today.AddDays(-1).String()})
	c.ActingAs(owner).PostJSON("/m365/"+itoa(tenant.ID)+"/subscriptions", map[string]any{
		"product": "Business Premium", "seats": 8, "term": "annual", "renews_on": today.AddDays(30).String(), "bills_as": "none",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))
	c.ActingAs(owner).PostJSON("/m365/"+itoa(tenant.ID)+"/subscriptions", map[string]any{
		"product": "Exchange Online", "seats": 2, "term": "monthly", "renews_on": today.AddDays(3).String(), "bills_as": "none",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))

	remind := func() int {
		sent, err := m365.Remind(c.Context())
		if err != nil {
			t.Fatal(err)
		}
		return sent
	}
	if sent := remind(); sent != 2 {
		t.Fatalf("the first run sent %d reminders, want the 30 day renewal and the ended GDAP", sent)
	}
	if sent := remind(); sent != 0 {
		t.Fatalf("a second run the same day sent %d", sent)
	}
	c.AssertDatabaseHas("m365_tenants", db.Values{"id": tenant.ID, "gdap_reminder": 0})

	c.Travel(23 * 24 * time.Hour)
	if sent := remind(); sent != 1 {
		t.Fatalf("seven days out sent %d, want the 7 day renewal", sent)
	}
	c.AssertDatabaseHas("m365_subscriptions", db.Values{"product": "Business Premium", "renewal_reminder": 7})
}

func TestM365FollowsAssignedClientsAndHasTools(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, m365.ViewPermission, m365.ManagePermission)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	theirTenant := addTenant(t, c, owner, theirs, map[string]any{"name": "Theirs"})

	created, err := callTool(c, tech, "m365_create", map[string]any{"client_id": mine.ID, "name": "Mine", "domain": "mine.onmicrosoft.com", "directory_id": "11111111-2222-3333-4444-555555555555"})
	if err != nil {
		t.Fatal(err)
	}
	tenantID := created.(map[string]any)["tenant"].(map[string]any)["id"].(int64)
	c.AssertDatabaseHas("m365_tenants", db.Values{"id": tenantID, "tenant_id": "11111111-2222-3333-4444-555555555555", "admin_access": "gdap"})
	if _, err := callTool(c, tech, "m365_create", map[string]any{"client_id": theirs.ID, "name": "Sneaky", "domain": "x"}); err == nil {
		t.Error("m365_create added a tenant for a client they aren't assigned to")
	}

	added, err := callTool(c, tech, "m365_add_subscription", map[string]any{"tenant_id": tenantID, "product": "Business Standard", "seats": 6, "assigned": 4})
	if err != nil {
		t.Fatal(err)
	}
	subscriptionID := added.(map[string]any)["subscription"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, tech, "m365_update_subscription", map[string]any{"subscription_id": subscriptionID, "seats": 5}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("m365_subscriptions", db.Values{"id": subscriptionID, "seats": 5, "assigned": 4})

	listed := runTool(t, c, tech, "m365_list", map[string]any{})
	if !strings.Contains(listed, `"Mine"`) || strings.Contains(listed, `"Theirs"`) {
		t.Fatalf("m365_list = %s", listed)
	}
	if _, err := callTool(c, tech, "m365_get", map[string]any{"tenant_id": theirTenant.ID}); err == nil {
		t.Error("m365_get reached a tenant of a client they aren't assigned to")
	}
	c.ActingAs(tech).Get("/m365/" + itoa(theirTenant.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/m365").AssertPropMissing("tenants.1")
}

// fakeMicrosoft answers the sign-in and Graph calls a sync makes for one client tenant.
func fakeMicrosoft(c *laraveltest.Client, mfa bool) *httpclienttest.Fake {
	return httpclienttest.New(c).PreventStrayRequests().
		Respond("login.microsoftonline.com/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Data()["client_secret"] != "app-secret" {
				return httpclienttest.JSON(map[string]any{"error": "invalid_client", "error_description": "AADSTS7000215: Invalid client secret provided.\r\nTrace ID: x"}).WithStatus(http.StatusUnauthorized)
			}
			if strings.Contains(req.URL, "/nobody.onmicrosoft.com/") {
				return httpclienttest.JSON(map[string]any{"error": "unauthorized_client", "error_description": "AADSTS700016: Application with identifier 'app-id' was not found in the directory."}).WithStatus(http.StatusBadRequest)
			}
			claims := base64.RawURLEncoding.EncodeToString([]byte(`{"tid":"aaaa-bbbb"}`))
			return httpclienttest.JSON(map[string]any{"access_token": "header." + claims + ".signature", "token_type": "Bearer"})
		})).
		Respond("graph.microsoft.com/v1.0/subscribedSkus*", httpclienttest.JSON(map[string]any{"value": []any{
			map[string]any{"skuId": "sku-spb", "skuPartNumber": "SPB", "appliesTo": "User", "capabilityStatus": "Enabled", "consumedUnits": 3, "prepaidUnits": map[string]any{"enabled": 5}},
			map[string]any{"skuId": "sku-exch", "skuPartNumber": "EXCHANGESTANDARD", "appliesTo": "User", "capabilityStatus": "Enabled", "consumedUnits": 1, "prepaidUnits": map[string]any{"enabled": 1}},
			map[string]any{"skuId": "sku-flow", "skuPartNumber": "FLOW_FREE", "appliesTo": "User", "capabilityStatus": "Enabled", "consumedUnits": 2, "prepaidUnits": map[string]any{"enabled": 10000}},
		}})).
		Respond("graph.microsoft.com/v1.0/users*", httpclienttest.JSON(map[string]any{"value": []any{
			map[string]any{"id": "u1", "displayName": "Ada", "userPrincipalName": "ada@craft.example", "accountEnabled": true, "userType": "Member", "assignedLicenses": []any{map[string]any{"skuId": "sku-spb"}}},
			map[string]any{"id": "u2", "displayName": "Bob", "userPrincipalName": "bob@craft.example", "accountEnabled": true, "userType": "Member", "assignedLicenses": []any{map[string]any{"skuId": "sku-spb"}, map[string]any{"skuId": "sku-exch"}}},
			map[string]any{"id": "u3", "displayName": "Cy", "userPrincipalName": "cy@craft.example", "accountEnabled": false, "userType": "Member", "assignedLicenses": []any{map[string]any{"skuId": "sku-spb"}}},
			map[string]any{"id": "g1", "displayName": "Guest", "userPrincipalName": "guest#EXT#@craft.example", "accountEnabled": true, "userType": "Guest", "assignedLicenses": []any{}},
		}})).
		Respond("graph.microsoft.com/v1.0/reports/*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			if !mfa {
				return httpclienttest.JSON(map[string]any{"error": map[string]any{"code": "Authentication_RequestFromNonPremiumTenantOrB2CTenant", "message": "Neither tenant is B2C or tenant doesn't have premium license"}}).WithStatus(http.StatusForbidden)
			}
			return httpclienttest.JSON(map[string]any{"value": []any{
				map[string]any{"id": "u1", "isMfaRegistered": true, "isAdmin": true},
				map[string]any{"id": "u2", "isMfaRegistered": false, "isAdmin": false},
			}})
		}))
}

func TestATenantConnectsThroughConsentAndSyncsLicensesUsersAndMFA(t *testing.T) {
	c := tests.New(t)
	fakeMicrosoft(c, true)
	owner := tests.Owner(c)
	client := tests.Client(c)
	agreement := perUserAgreement(t, c, client)
	tenant := addTenant(t, c, owner, client, map[string]any{"seats_follow_microsoft": true})
	c.ActingAs(owner).PostJSON("/m365/"+itoa(tenant.ID)+"/subscriptions", map[string]any{
		"product": "Business Premium", "sku": "spb", "seats": 4, "term": "annual", "agreement_id": agreement.ID, "bills_as": "users",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))

	c.ActingAs(owner).From("/settings/integrations").PutJSON("/settings/integrations/m365", map[string]any{"values": map[string]string{
		"client_id": "app-id", "home_tenant": "hdf.onmicrosoft.com", "client_secret": "wrong",
	}}).AssertInvalid("m365.client_secret")
	c.ActingAs(owner).PutJSON("/settings/integrations/m365", map[string]any{"values": map[string]string{
		"client_id": "app-id", "home_tenant": "hdf.onmicrosoft.com", "client_secret": "app-secret",
	}}).AssertRedirect("/settings/integrations")

	show := tests.Page(c.ActingAs(owner).Get("/m365/"+itoa(tenant.ID)), "M365/Show")
	link := show.Prop[string]("graph.consent_url")
	if !strings.HasPrefix(link, "https://login.microsoftonline.com/craftcoffee.onmicrosoft.com/adminconsent?") || !strings.Contains(link, "client_id=app-id") {
		t.Fatalf("the consent link is %q", link)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	state := parsed.Query().Get("state")
	c.ActingAs(tests.Owner(c)).Get("/m365/consent?admin_consent=True&tenant=AAAA-BBBB&state=" + url.QueryEscape(state)).AssertRedirect("/m365")
	c.AssertDatabaseHas("m365_tenants", db.Values{"id": tenant.ID, "graph_consented_at": nil})

	c.ActingAs(owner).Get("/m365/consent?admin_consent=True&tenant=AAAA-BBBB&state=" + url.QueryEscape(state)).AssertRedirect("/m365/" + itoa(tenant.ID))
	c.AssertDatabaseHas("m365_tenants", db.Values{"id": tenant.ID, "tenant_id": "aaaa-bbbb", "graph_error": nil})
	c.AssertDatabaseCount("m365_users", 3)
	c.AssertDatabaseHas("m365_subscriptions", db.Values{"tenant_id": tenant.ID, "sku": "spb", "seats": 5, "assigned": 3, "microsoft_seats": 5})
	c.AssertDatabaseHas("m365_subscriptions", db.Values{"tenant_id": tenant.ID, "sku": "EXCHANGESTANDARD", "product": "Exchange Online (Plan 1)", "seats": 1, "bills_as": "none"})
	c.AssertDatabaseMissing("m365_subscriptions", db.Values{"sku": "FLOW_FREE"})
	if got := agreementNow(t, c, agreement.ID).Quantity; got != 5 {
		t.Fatalf("the agreement bills %d users after the sync, want Microsoft's 5", got)
	}

	users := runTool(t, c, owner, "m365_list_users", map[string]any{"tenant_id": tenant.ID, "without_mfa": true})
	if !strings.Contains(users, "bob@craft.example") || strings.Contains(users, "ada@craft.example") || !strings.Contains(users, `"disabled_licensed":1`) {
		t.Fatalf("m365_list_users = %s", users)
	}
	if dashboard := c.ActingAs(owner).Get("/"); !strings.Contains(dashboard.Body, "1 licensed user without MFA") {
		t.Fatal("the dashboard didn't flag the user without MFA")
	}
}

func TestASyncWithoutEntraP1StillReadsLicenses(t *testing.T) {
	c := tests.New(t)
	fakeMicrosoft(c, false)
	owner := tests.Owner(c)
	tenant := addTenant(t, c, owner, tests.Client(c), nil)
	c.ActingAs(owner).PutJSON("/settings/integrations/m365", map[string]any{"values": map[string]string{
		"client_id": "app-id", "home_tenant": "hdf.onmicrosoft.com", "client_secret": "app-secret",
	}}).AssertRedirect("/settings/integrations")

	stranger := addTenant(t, c, owner, tests.Client(c), map[string]any{"name": "Nobody", "domain": "nobody.onmicrosoft.com"})
	if _, err := callTool(c, owner, "m365_sync", map[string]any{"tenant_id": stranger.ID}); err == nil || !strings.Contains(err.Error(), "AADSTS700016") {
		t.Fatalf("a tenant nobody consented for synced: %v", err)
	}
	c.AssertDatabaseHas("m365_tenants", db.Values{"id": stranger.ID, "graph_consented_at": nil})

	// The client's admin approved through a sent link, so the first sync finds the consent.
	synced, err := m365.Sync(c.Context(), tenant, nil)
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("m365_tenants", db.Values{"id": tenant.ID, "tenant_id": "aaaa-bbbb"})
	if synced.MFAKnown || synced.Users != 3 || synced.Licenses != 2 || synced.Added != 2 {
		t.Fatalf("the sync found %+v", synced)
	}
	c.AssertDatabaseHas("m365_users", db.Values{"user_principal_name": "bob@craft.example", "mfa_registered": nil})
}
