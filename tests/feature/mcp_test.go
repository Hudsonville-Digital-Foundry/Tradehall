package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"tradehall/core/models"
	"tradehall/modules/mcp"
	"tradehall/tests"
)

func rpc(method string, params any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
}

func personalToken(t *testing.T, c *laraveltest.Client, user *models.User) string {
	t.Helper()

	_, token, err := mcp.Personal(c.Context(), user, "Claude Desktop")
	if err != nil {
		t.Fatal(err)
	}

	return token
}

func TestTheMCPEndpointAsksForAToken(t *testing.T) {
	c := tests.New(t)

	res := c.PostJSON("/mcp", rpc("tools/list", nil)).AssertUnauthorized()
	if !strings.Contains(res.Header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource") {
		t.Errorf("WWW-Authenticate is %q", res.Header.Get("WWW-Authenticate"))
	}

	c.GetJSON("/.well-known/oauth-authorization-server").AssertOK().
		AssertJSONPath("code_challenge_methods_supported", []string{"S256"})
}

func TestAPersonalTokenListsAndCallsTheToolsItsRolePermits(t *testing.T) {
	c := tests.New(t)
	user := tests.StaffWith(c, "mcp.connect", "clients.view")
	client := tests.Client(c)
	token := personalToken(t, c, user)

	c.WithToken(token).PostJSON("/mcp", rpc("initialize", map[string]any{"protocolVersion": "2025-11-25"})).
		AssertOK().AssertJSONPath("result.serverInfo.title", "Tradehall")

	tools := c.WithToken(token).PostJSON("/mcp", rpc("tools/list", nil)).AssertOK().JSON[struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}]()
	names := []string{}
	for _, tool := range tools.Result.Tools {
		names = append(names, tool.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "clients_search") || strings.Contains(strings.Join(names, ","), "invoicing_") {
		t.Errorf("the token sees %v", names)
	}

	c.WithToken(token).PostJSON("/mcp", rpc("tools/call", map[string]any{
		"name": "clients_get", "arguments": map[string]any{"client_id": client.ID},
	})).AssertOK().AssertJSONPath("result.isError", false).AssertSee(client.Name)

	c.WithToken(token).PostJSON("/mcp", rpc("tools/call", map[string]any{
		"name": "invoicing_list_invoices", "arguments": map[string]any{},
	})).AssertOK().AssertJSONPath("result.isError", true)
}

func TestStaffWithoutThePermissionCannotConnect(t *testing.T) {
	c := tests.New(t)
	token := personalToken(t, c, tests.StaffWith(c, "clients.view"))

	c.WithToken(token).PostJSON("/mcp", rpc("tools/list", nil)).AssertUnauthorized()
}

func TestAClientConnectsThroughOAuthWithPKCE(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	redirect := "http://localhost:6274/callback"

	registered := c.PostJSON("/oauth/register", map[string]any{
		"client_name": "Inspector", "redirect_uris": []string{redirect},
	}).AssertCreated().JSON[struct {
		ClientID string `json:"client_id"`
	}]()

	verifier := strings.Repeat("v", 64)
	query := url.Values{
		"response_type": {"code"}, "client_id": {registered.ClientID}, "redirect_uri": {redirect},
		"state": {"xyz"}, "code_challenge": {mcp.PKCEChallenge(verifier)}, "code_challenge_method": {"S256"},
	}
	tests.Page(c.ActingAs(owner).Get("/oauth/authorize?"+query.Encode()), "Mcp/Authorize").
		AssertProp("client_name", "Inspector")

	approved := c.ActingAs(owner).WithoutRedirects().PostJSON("/oauth/authorize", map[string]any{
		"client_id": registered.ClientID, "redirect_uri": redirect, "state": "xyz",
		"code_challenge": mcp.PKCEChallenge(verifier), "approve": true,
	})
	location, err := url.Parse(approved.Header.Get("Location") + approved.Header.Get("X-Inertia-Location"))
	if err != nil || location.Query().Get("state") != "xyz" || location.Query().Get("code") == "" {
		t.Fatalf("approval sent the browser to %q", approved.Header.Get("Location"))
	}

	exchange := url.Values{
		"grant_type": {"authorization_code"}, "code": {location.Query().Get("code")}, "client_id": {registered.ClientID},
		"redirect_uri": {redirect}, "code_verifier": {verifier},
	}
	tokens := c.PostBody("/oauth/token", "application/x-www-form-urlencoded", []byte(exchange.Encode())).AssertOK().JSON[struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}]()

	c.WithToken(tokens.AccessToken).PostJSON("/mcp", rpc("tools/list", nil)).AssertOK()

	// A code works once.
	c.PostBody("/oauth/token", "application/x-www-form-urlencoded", []byte(exchange.Encode())).AssertBadRequest()

	refreshed := c.PostBody("/oauth/token", "application/x-www-form-urlencoded", []byte(url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "client_id": {registered.ClientID},
	}.Encode())).AssertOK().JSON[struct {
		AccessToken string `json:"access_token"`
	}]()
	if refreshed.AccessToken == "" || refreshed.AccessToken == tokens.AccessToken {
		t.Error("refreshing didn't issue a new access token")
	}
}
