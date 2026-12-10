package feature_test

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/agreements"
	"tradehall/modules/onepassword"
	"tradehall/tests"
)

const (
	opAccountID = "WX52YXL2MVEPBK43P3R4XMWKXI"
	opClientID  = "H3WVOKGN4B7JXQYCQ6DJFAW5ZU"
	opSecret    = "kq7rV2mXt9pL4wZy8nB1cD6fG3hJ5sA0eUoQ2iR8tYv"
)

func addOnePassword(t *testing.T, c *laraveltest.Client, user *models.User, client *models.Client, values map[string]any) onepassword.Account {
	t.Helper()
	body := map[string]any{
		"client_id": client.ID, "name": "Creekside Shores", "region": "com", "plan": "business", "seats": 3,
		"billing": "monthly", "bills_as": "none",
	}
	for key, value := range values {
		body[key] = value
	}
	c.ActingAs(user).PostJSON("/1password", body).AssertRedirectContains("/1password/")
	account, err := model.Query[onepassword.Account]().WhereEq("client_id", client.ID).OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return account
}

// fake1Password answers the token and list-users calls a sync makes, for one OAuth application in
// one account, over two pages.
func fake1Password(c *laraveltest.Client) *httpclienttest.Fake {
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(opClientID+":"+opSecret))

	return httpclienttest.New(c).PreventStrayRequests().
		Respond("api.1password.com/v1/oauth/token", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("Authorization") != basic || req.Data()["grant_type"] != "client_credentials" {
				return httpclienttest.JSON(map[string]any{"error": "invalid_client", "error_description": "client authentication failed"}).WithStatus(http.StatusUnauthorized)
			}
			return httpclienttest.JSON(map[string]any{"access_token": "op_o_c_token", "token_type": "Bearer", "expires_in": 900, "scope": "users.view"})
		})).
		Respond("api.1password.com/v1/accounts/*", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Header.Get("Authorization") != "Bearer op_o_c_token" {
				return httpclienttest.JSON(map[string]any{"code": "unauthenticated", "message": "invalid access token"}).WithStatus(http.StatusUnauthorized)
			}
			if !strings.Contains(req.URL, "/v1/accounts/"+opAccountID+"/users") {
				return httpclienttest.JSON(map[string]any{"code": "permission_denied", "message": "account_uuid_mismatch"}).WithStatus(http.StatusForbidden)
			}
			if strings.Contains(req.URL, "page_token=CAIQAg") {
				return httpclienttest.JSON(map[string]any{"results": []any{
					map[string]any{"id": "56YE2TYN2VFYRLNSHKPW5NVT5E", "email": "riley@creeksideshores.com", "display_name": "Riley", "state": "SUSPENDED", "create_time": "2025-03-20T09:15:00Z"},
				}})
			}
			return httpclienttest.JSON(map[string]any{"next_page_token": "CAIQAg", "results": []any{
				map[string]any{"id": "IR7VJHJ36JHINBFAD7V2T5MP3E", "email": "Wendy@creeksideshores.com", "display_name": "Wendy", "state": "ACTIVE", "create_time": "2024-01-15T10:30:00Z"},
				map[string]any{"id": "AB7VJHJ36JHINBFAD7V2T5MP3E", "email": "board@creeksideshores.com", "display_name": "", "state": "ACTIVE", "create_time": "2024-02-15T10:30:00Z"},
				map[string]any{"id": "CD7VJHJ36JHINBFAD7V2T5MP3E", "email": "treasurer@creeksideshores.com", "display_name": "Treasurer", "state": "ACTIVE", "create_time": "2024-02-16T10:30:00Z"},
				map[string]any{"id": "EF7VJHJ36JHINBFAD7V2T5MP3E", "email": "secretary@creeksideshores.com", "display_name": "Secretary", "state": "ACTIVE", "create_time": "2024-02-17T10:30:00Z"},
			}})
		}))
}

func TestA1PasswordAccountSyncsUsersAndItsSeatsSetTheAgreement(t *testing.T) {
	c := tests.New(t)
	fake := fake1Password(c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	agreement := perUserAgreement(t, c, client, agreements.LineTerms{Description: "1Password Business", Quantity: numeric.FromInt(1), UnitPrice: numeric.FromInt(10)})

	account := addOnePassword(t, c, owner, client, map[string]any{
		"account_uuid": strings.ToLower(opAccountID), "oauth_client_id": opClientID, "client_secret": opSecret,
		"cost": "7.99", "agreement_id": agreement.ID, "bills_as": "line", "line": "1Password Business",
	})
	if account.AccountUUID == nil || *account.AccountUUID != opAccountID {
		t.Fatalf("account ID saved as %v", account.AccountUUID)
	}
	if account.ClientSecret == nil || strings.Contains(*account.ClientSecret, opSecret) {
		t.Fatal("the client secret wasn't encrypted")
	}
	if got := agreementNow(t, c, agreement.ID).Lines[0].Quantity; !got.Equal(numeric.FromInt(3)) {
		t.Fatalf("the agreement's add-on bills %s after adding 3 seats", got)
	}

	page := c.ActingAs(owner).Get("/1password/" + itoa(account.ID))
	if strings.Contains(page.Body, opSecret) || strings.Contains(page.Body, *account.ClientSecret) {
		t.Fatal("the account page shows the client secret")
	}
	show := tests.Page(page, "OnePassword/Show")
	if show.Prop[string]("account.monthly_cost") != "23.97" || show.Prop[string]("account.billed.billed_monthly") != "30.00" {
		t.Fatalf("the page shows cost %q and billed %q", show.Prop[string]("account.monthly_cost"), show.Prop[string]("account.billed.billed_monthly"))
	}

	c.ActingAs(owner).Post("/1password/"+itoa(account.ID)+"/syncs", nil).AssertRedirect("/1password/" + itoa(account.ID))
	c.AssertDatabaseHas("onepassword_accounts", db.Values{"id": account.ID, "active_users": 4, "suspended_users": 1, "seats": 3, "sync_error": nil})
	c.AssertDatabaseCount("onepassword_users", 5)
	c.AssertDatabaseHas("onepassword_users", db.Values{"email": "wendy@creeksideshores.com", "suspended": false})
	c.AssertDatabaseHas("onepassword_users", db.Values{"email": "board@creeksideshores.com", "name": "board@creeksideshores.com"})
	c.AssertDatabaseHas("onepassword_users", db.Values{"email": "riley@creeksideshores.com", "suspended": true})
	if got := agreementNow(t, c, agreement.ID).Lines[0].Quantity; !got.Equal(numeric.FromInt(3)) {
		t.Fatalf("a sync without seats following active users changed the agreement to %s", got)
	}
	for _, req := range fake.Sent() {
		if strings.Contains(req.URL, "/users") && (req.Method != http.MethodGet || req.Header.Get("User-Agent") == "") {
			t.Fatalf("the sync sent %s %s without a User-Agent, or wrote to 1Password", req.Method, req.URL)
		}
	}

	if _, err := callTool(c, owner, "onepassword_update", map[string]any{"account_id": account.ID, "seats_follow_active": true}); err != nil {
		t.Fatal(err)
	}
	synced := runTool(t, c, owner, "onepassword_sync", map[string]any{"account_id": account.ID})
	if !strings.Contains(synced, `"seats":4`) || !strings.Contains(synced, `"agreement_updated":true`) {
		t.Fatalf("onepassword_sync = %s", synced)
	}
	if got := agreementNow(t, c, agreement.ID).Lines[0].Quantity; !got.Equal(numeric.FromInt(4)) {
		t.Fatalf("the agreement bills %s after the sync, want the 4 active users", got)
	}

	suspended := runTool(t, c, owner, "onepassword_list_users", map[string]any{"account_id": account.ID, "suspended": true})
	if !strings.Contains(suspended, "riley@creeksideshores.com") || strings.Contains(suspended, "wendy@") {
		t.Fatalf("onepassword_list_users = %s", suspended)
	}
	if got := runTool(t, c, owner, "onepassword_get", map[string]any{"account_id": account.ID}); strings.Contains(got, *account.ClientSecret) || strings.Contains(got, "client_secret\"") {
		t.Fatalf("onepassword_get shows the secret: %s", got)
	}
}

func TestA1PasswordSyncSaysWhatIsWrong(t *testing.T) {
	c := tests.New(t)
	fake1Password(c)
	owner := tests.Owner(c)
	client := tests.Client(c)

	wrongSecret := addOnePassword(t, c, owner, client, map[string]any{"account_uuid": opAccountID, "oauth_client_id": opClientID, "client_secret": "nope"})
	if _, err := callTool(c, owner, "onepassword_sync", map[string]any{"account_id": wrongSecret.ID}); err == nil || !strings.Contains(err.Error(), "client ID and secret") {
		t.Fatalf("a sync with the wrong secret said %v", err)
	}
	c.AssertDatabaseHas("onepassword_accounts", db.Values{"id": wrongSecret.ID, "connected_at": nil})

	otherAccount := addOnePassword(t, c, owner, client, map[string]any{"account_uuid": "ZZ52YXL2MVEPBK43P3R4XMWKXI", "oauth_client_id": opClientID, "client_secret": opSecret})
	if _, err := callTool(c, owner, "onepassword_sync", map[string]any{"account_id": otherAccount.ID}); err == nil || !strings.Contains(err.Error(), "account ID doesn't belong") {
		t.Fatalf("a sync with another account's ID said %v", err)
	}

	teams := addOnePassword(t, c, owner, client, map[string]any{"plan": "teams", "account_uuid": opAccountID, "oauth_client_id": opClientID, "client_secret": opSecret})
	if _, err := onepassword.Sync(c.Context(), teams, nil); err == nil || !strings.Contains(err.Error(), "Teams") {
		t.Fatalf("a Teams sync said %v", err)
	}
	c.AssertDatabaseCount("onepassword_users", 0)

	c.ActingAs(owner).PostJSON("/1password", map[string]any{
		"client_id": client.ID, "name": "Bad", "region": "com", "plan": "business", "billing": "monthly", "bills_as": "none", "account_uuid": "short",
	}).AssertInvalid("account_uuid")
}

func Test1PasswordFollowsAssignedClientsAndKeepsTheSecretOnEdit(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, onepassword.ViewPermission, onepassword.ManagePermission)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	theirAccount := addOnePassword(t, c, owner, theirs, map[string]any{"name": "Theirs"})

	created, err := callTool(c, tech, "onepassword_create", map[string]any{"client_id": mine.ID, "name": "Mine", "plan": "business", "seats": 5, "cost": "7.99"})
	if err != nil {
		t.Fatal(err)
	}
	accountID := created.(map[string]any)["account"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, tech, "onepassword_create", map[string]any{"client_id": theirs.ID, "name": "Sneaky", "plan": "business"}); err == nil {
		t.Error("onepassword_create added an account for a client they aren't assigned to")
	}
	if _, err := callTool(c, tech, "onepassword_update", map[string]any{"account_id": accountID, "plan": "families"}); err == nil {
		t.Error("onepassword_update took a plan Tradehall doesn't know")
	}
	listed := runTool(t, c, tech, "onepassword_list", map[string]any{})
	if !strings.Contains(listed, `"Mine"`) || strings.Contains(listed, `"Theirs"`) || !strings.Contains(listed, `"monthly_cost":"39.95"`) {
		t.Fatalf("onepassword_list = %s", listed)
	}
	if _, err := callTool(c, tech, "onepassword_get", map[string]any{"account_id": theirAccount.ID}); err == nil {
		t.Error("onepassword_get reached an account of a client they aren't assigned to")
	}
	c.ActingAs(tech).Get("/1password/" + itoa(theirAccount.ID)).AssertNotFound()

	withSecret := addOnePassword(t, c, owner, mine, map[string]any{"account_uuid": opAccountID, "oauth_client_id": opClientID, "client_secret": opSecret})
	c.ActingAs(owner).PutJSON("/1password/"+itoa(withSecret.ID), map[string]any{
		"client_id": mine.ID, "name": "Renamed", "region": "com", "plan": "business", "seats": 3, "billing": "monthly", "bills_as": "none",
		"account_uuid": opAccountID, "oauth_client_id": opClientID, "client_secret": "",
	}).AssertRedirect("/1password/" + itoa(withSecret.ID))
	after, err := model.Find[onepassword.Account](c.Context(), withSecret.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Name != "Renamed" || after.ClientSecret == nil || *after.ClientSecret != *withSecret.ClientSecret {
		t.Fatal("saving without a new secret lost the saved one")
	}
	tests.Page(c.ActingAs(owner).Get("/clients/"+itoa(mine.ID)+"/1password"), "OnePassword/ClientTab")
	tests.Page(c.ActingAs(owner).Get("/1password/"+itoa(withSecret.ID)+"/edit"), "OnePassword/Form")
}
