package feature_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/modules/workspace"
	"tradehall/tests"
)

func addWorkspace(t *testing.T, c *laraveltest.Client, user *models.User, client *models.Client, values map[string]any) workspace.Customer {
	t.Helper()
	body := map[string]any{"client_id": client.ID, "name": "Craft Coffee", "domain": "craftcoffee.com", "portal_visible": true}
	for key, value := range values {
		body[key] = value
	}
	c.ActingAs(user).PostJSON("/workspace", body).AssertRedirectContains("/workspace/")
	customer, err := model.Query[workspace.Customer]().WhereEq("client_id", client.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return customer
}

// serviceAccountKey is a key file like the one Google hands out, with a fresh RSA key.
func serviceAccountKey(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file, err := json.MarshalIndent(map[string]string{
		"type": "service_account", "project_id": "hdf-tradehall", "private_key_id": "abc123",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "tradehall@hdf-tradehall.iam.gserviceaccount.com", "client_id": "104857600000000000001",
		"token_uri": "https://oauth2.googleapis.com/token",
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	return string(file)
}

// claimsOf reads the claims of the JWT a token request carries.
func claimsOf(req *httpclienttest.Request) map[string]any {
	assertion, _ := req.Data()["assertion"].(string)
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		return nil
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	claims := map[string]any{}
	_ = json.Unmarshal(body, &claims)

	return claims
}

// fakeGoogle answers the token, Directory, and License Manager calls a sync makes. Only the
// craftcoffee.com admin's account delegates to the service account.
func fakeGoogle(c *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(c).PreventStrayRequests().
		Respond("oauth2.googleapis.com/token", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			claims := claimsOf(req)
			if req.Data()["grant_type"] != "urn:ietf:params:oauth:grant-type:jwt-bearer" || claims["iss"] != "tradehall@hdf-tradehall.iam.gserviceaccount.com" {
				return httpclienttest.JSON(map[string]any{"error": "invalid_grant", "error_description": "Invalid JWT Signature."}).WithStatus(http.StatusBadRequest)
			}
			if sub, ok := claims["sub"].(string); ok && sub != "michael@craftcoffee.com" {
				return httpclienttest.JSON(map[string]any{"error": "unauthorized_client", "error_description": "Client is unauthorized to retrieve access tokens using this method, or client not authorized for any of the scopes requested."}).WithStatus(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"access_token": "ya29.token", "token_type": "Bearer", "expires_in": 3599})
		})).
		Respond("admin.googleapis.com/admin/directory/v1/users*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if strings.Contains(req.URL, "pageToken=two") {
				return httpclienttest.JSON(map[string]any{"users": []any{
					map[string]any{"id": "4", "primaryEmail": "dee@craftcoffee.com", "name": map[string]any{"fullName": "Dee"}, "suspended": true, "isEnrolledIn2Sv": false, "isEnforcedIn2Sv": true, "lastLoginTime": "1970-01-01T00:00:00.000Z", "customerId": "C01abc23d"},
				}})
			}
			return httpclienttest.JSON(map[string]any{"nextPageToken": "two", "users": []any{
				map[string]any{"id": "1", "primaryEmail": "michael@craftcoffee.com", "name": map[string]any{"fullName": "Michael"}, "isAdmin": true, "isEnrolledIn2Sv": true, "isEnforcedIn2Sv": true, "lastLoginTime": "2026-12-09T14:00:00.000Z", "customerId": "C01abc23d"},
				map[string]any{"id": "2", "primaryEmail": "Todd@craftcoffee.com", "name": map[string]any{"fullName": "Todd"}, "isEnrolledIn2Sv": false, "isEnforcedIn2Sv": false, "customerId": "C01abc23d"},
				map[string]any{"id": "3", "primaryEmail": "orders@craftcoffee.com", "name": map[string]any{"fullName": "Orders"}, "isEnrolledIn2Sv": true, "isEnforcedIn2Sv": false, "customerId": "C01abc23d"},
			}})
		})).
		Respond("licensing.googleapis.com/apps/licensing/v1/product/Google-Apps/users*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if !strings.Contains(req.URL, "customerId=C01abc23d") {
				return httpclienttest.JSON(map[string]any{"error": map[string]any{"code": 400, "message": "Invalid customerId", "status": "INVALID_ARGUMENT"}}).WithStatus(http.StatusBadRequest)
			}
			return httpclienttest.JSON(map[string]any{"items": []any{
				map[string]any{"userId": "michael@craftcoffee.com", "skuId": "1010020028", "skuName": "Google Workspace Business Standard"},
				map[string]any{"userId": "todd@craftcoffee.com", "skuId": "1010020028", "skuName": "Google Workspace Business Standard"},
				map[string]any{"userId": "dee@craftcoffee.com", "skuId": "1010020028", "skuName": "Google Workspace Business Standard"},
				map[string]any{"userId": "orders@craftcoffee.com", "skuId": "1010020027", "skuName": "Google Workspace Business Starter"},
			}})
		}))
}

func TestAWorkspaceAccountSyncsUsersLicensesAnd2SVThroughDelegation(t *testing.T) {
	c := tests.New(t)
	fake := fakeGoogle(c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	agreement := perUserAgreement(t, c, client)
	customer := addWorkspace(t, c, owner, client, map[string]any{"admin_email": "michael@craftcoffee.com", "seats_follow_assigned": true})
	c.ActingAs(owner).PostJSON("/workspace/"+itoa(customer.ID)+"/subscriptions", map[string]any{
		"product": "Business Standard", "sku": "1010020028", "seats": 2, "plan": "flexible", "agreement_id": agreement.ID, "bills_as": "users",
	}).AssertRedirect("/workspace/" + itoa(customer.ID))

	if _, err := callTool(c, owner, "workspace_sync", map[string]any{"customer_id": customer.ID}); err == nil || !strings.Contains(err.Error(), "Settings > Integrations") {
		t.Fatalf("a sync without a service account went ahead: %v", err)
	}
	c.ActingAs(owner).From("/settings/integrations").PutJSON("/settings/integrations/workspace", map[string]any{"values": map[string]string{
		"key": `{"type": "authorized_user"}`,
	}}).AssertInvalid("workspace.key")
	key := serviceAccountKey(t)
	c.ActingAs(owner).PutJSON("/settings/integrations/workspace", map[string]any{"values": map[string]string{"key": key}}).
		AssertRedirect("/settings/integrations")
	if strings.Contains(c.ActingAs(owner).Get("/settings/integrations").Body, "BEGIN PRIVATE KEY") {
		t.Fatal("the integrations page shows the private key")
	}

	show := tests.Page(c.ActingAs(owner).Get("/workspace/"+itoa(customer.ID)), "Workspace/Show")
	if got := show.Prop[string]("google.client_id"); got != "104857600000000000001" {
		t.Fatalf("the page shows client ID %q for delegation", got)
	}

	c.ActingAs(owner).Post("/workspace/"+itoa(customer.ID)+"/syncs", nil).AssertRedirect("/workspace/" + itoa(customer.ID))
	c.AssertDatabaseHas("workspace_customers", db.Values{"id": customer.ID, "google_id": "C01abc23d", "sync_error": nil})
	c.AssertDatabaseCount("workspace_users", 4)
	c.AssertDatabaseHas("workspace_users", db.Values{"email": "todd@craftcoffee.com", "enrolled_2sv": false, "enforced_2sv": false})
	c.AssertDatabaseHas("workspace_users", db.Values{"email": "dee@craftcoffee.com", "suspended": true, "last_login_at": nil})
	c.AssertDatabaseHas("workspace_subscriptions", db.Values{"customer_id": customer.ID, "sku": "1010020028", "seats": 3, "assigned": 3})
	c.AssertDatabaseHas("workspace_subscriptions", db.Values{"customer_id": customer.ID, "sku": "1010020027", "product": "Google Workspace Business Starter", "seats": 1, "bills_as": "none"})
	if got := agreementNow(t, c, agreement.ID).Quantity; got != 3 {
		t.Fatalf("the agreement bills %d users after the sync, want the 3 assigned", got)
	}
	tokenCalls := 0
	for _, req := range fake.Sent() {
		if strings.Contains(req.URL, "oauth2.googleapis.com") {
			tokenCalls++
			if claims := claimsOf(req); tokenCalls > 1 && (claims["sub"] != "michael@craftcoffee.com" || !strings.Contains(claims["scope"].(string), "admin.directory.user.readonly")) {
				t.Fatalf("the sync asked for a token with %v", claims)
			}
		}
	}

	users := runTool(t, c, owner, "workspace_list_users", map[string]any{"customer_id": customer.ID, "without_2sv": true})
	if !strings.Contains(users, "todd@craftcoffee.com") || strings.Contains(users, "michael@craftcoffee.com") || strings.Contains(users, "dee@craftcoffee.com") ||
		!strings.Contains(users, `"not_enforced":2`) || !strings.Contains(users, `"suspended_licensed":1`) {
		t.Fatalf("workspace_list_users = %s", users)
	}
	if dashboard := c.ActingAs(owner).Get("/"); !strings.Contains(dashboard.Body, "1 licensed user without 2-Step Verification") {
		t.Fatal("the dashboard didn't flag the user without 2-Step Verification")
	}
}

func TestAWorkspaceAccountWithoutDelegationSaysWhatToAllow(t *testing.T) {
	c := tests.New(t)
	fakeGoogle(c)
	owner := tests.Owner(c)
	c.ActingAs(owner).PutJSON("/settings/integrations/workspace", map[string]any{"values": map[string]string{"key": serviceAccountKey(t)}}).
		AssertRedirect("/settings/integrations")

	other := addWorkspace(t, c, owner, tests.Client(c), map[string]any{"name": "Elsewhere", "domain": "elsewhere.com", "admin_email": "admin@elsewhere.com"})
	_, err := callTool(c, owner, "workspace_sync", map[string]any{"customer_id": other.ID})
	if err == nil || !strings.Contains(err.Error(), "104857600000000000001") || !strings.Contains(err.Error(), "Domain-wide delegation") {
		t.Fatalf("a sync without delegation said %v", err)
	}
	c.AssertDatabaseHas("workspace_customers", db.Values{"id": other.ID, "connected_at": nil})
	c.AssertDatabaseCount("workspace_users", 0)

	noAdmin := addWorkspace(t, c, owner, tests.Client(c), map[string]any{"name": "No admin", "domain": "noadmin.com"})
	if _, err := workspace.Sync(c.Context(), noAdmin, nil); err == nil || !strings.Contains(err.Error(), "admin") {
		t.Fatalf("a sync with no admin named said %v", err)
	}
}

func TestWorkspaceFollowsAssignedClientsAndHasTools(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, workspace.ViewPermission, workspace.ManagePermission)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	theirAccount := addWorkspace(t, c, owner, theirs, map[string]any{"name": "Theirs"})

	created, err := callTool(c, tech, "workspace_create", map[string]any{"client_id": mine.ID, "name": "Mine", "domain": "Mine.example", "admin_email": "Admin@mine.example"})
	if err != nil {
		t.Fatal(err)
	}
	customerID := created.(map[string]any)["customer"].(map[string]any)["id"].(int64)
	c.AssertDatabaseHas("workspace_customers", db.Values{"id": customerID, "domain": "mine.example", "admin_email": "admin@mine.example"})
	if _, err := callTool(c, tech, "workspace_create", map[string]any{"client_id": theirs.ID, "name": "Sneaky", "domain": "x.example"}); err == nil {
		t.Error("workspace_create added an account for a client they aren't assigned to")
	}

	added, err := callTool(c, tech, "workspace_add_subscription", map[string]any{"customer_id": customerID, "product": "Business Starter", "seats": 6, "assigned": 4, "plan": "annual"})
	if err != nil {
		t.Fatal(err)
	}
	subscriptionID := added.(map[string]any)["subscription"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, tech, "workspace_update_subscription", map[string]any{"subscription_id": subscriptionID, "seats": 5}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("workspace_subscriptions", db.Values{"id": subscriptionID, "seats": 5, "assigned": 4, "plan": "annual"})
	if _, err := callTool(c, tech, "workspace_update_subscription", map[string]any{"subscription_id": subscriptionID, "plan": "monthly"}); err == nil {
		t.Error("workspace_update_subscription took a plan Google doesn't have")
	}

	listed := runTool(t, c, tech, "workspace_list", map[string]any{})
	if !strings.Contains(listed, `"Mine"`) || strings.Contains(listed, `"Theirs"`) {
		t.Fatalf("workspace_list = %s", listed)
	}
	if _, err := callTool(c, tech, "workspace_get", map[string]any{"customer_id": theirAccount.ID}); err == nil {
		t.Error("workspace_get reached an account of a client they aren't assigned to")
	}
	c.ActingAs(tech).Get("/workspace/" + itoa(theirAccount.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/workspace").AssertPropMissing("customers.1")
}

func TestAnnualWorkspaceRenewalsRemindOncePerThreshold(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	customer := addWorkspace(t, c, owner, client, nil)
	soon := date.Today(c.Context()).AddDays(7)
	c.ActingAs(owner).PostJSON("/workspace/"+itoa(customer.ID)+"/subscriptions", map[string]any{
		"product": "Business Standard", "seats": 4, "plan": "annual", "renews_on": soon.String(), "bills_as": "none",
	}).AssertRedirect("/workspace/" + itoa(customer.ID))
	c.ActingAs(owner).PostJSON("/workspace/"+itoa(customer.ID)+"/subscriptions", map[string]any{
		"product": "Business Starter", "seats": 2, "plan": "flexible", "renews_on": soon.String(), "bills_as": "none",
	}).AssertRedirect("/workspace/" + itoa(customer.ID))

	for want := range []int{1, 0} {
		sent, err := workspace.Remind(c.Context())
		if err != nil {
			t.Fatal(err)
		}
		if sent != 1-want {
			t.Fatalf("Remind sent %d on run %d", sent, want+1)
		}
	}
	c.AssertDatabaseHas("workspace_subscriptions", db.Values{"product": "Business Standard", "renewal_reminder": 7})
	c.AssertDatabaseHas("workspace_subscriptions", db.Values{"product": "Business Starter", "renewal_reminder": nil})

	portal := tests.ContactOf(c, client)
	page := tests.Page(c.ActingAs(portal).Get("/portal/workspace"), "Workspace/Portal")
	if page.Prop[string]("customers.0.subscriptions.0.product") == "" {
		t.Fatal("the portal doesn't list the account's licenses")
	}
	if strings.Contains(c.ActingAs(portal).Get("/portal/workspace").Body, "agreement_id") {
		t.Fatal("the portal sees billing details")
	}
}
