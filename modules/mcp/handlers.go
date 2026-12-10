package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/models"
)

const maxBody = 1 << 20

// Each staff member's assistants share these limits. A batch counts once, and an agent working
// through a long task stays well under them.
var (
	requestsPerMinute = rate.PerMinute(120)
	requestsPerHour   = rate.PerHour(2000)
	badTokenLimit     = rate.PerMinute(10)
)

// endpoint is the MCP endpoint. Every request carries a bearer token from OAuth or a personal
// token.
func endpoint(r *web.Request) *web.Response {
	var user *models.User
	if bearer := r.BearerToken(); bearer != "" {
		// A request with no token is how a client finds the OAuth server, so only wrong tokens count.
		guessKey := "mcp:bad-token:" + r.IP()
		if _, err := rate.Check(r, guessKey, badTokenLimit); err != nil {
			return web.Fail(err)
		}
		var err error
		if user, err = Authenticate(r, bearer); err != nil {
			return web.Fail(err)
		}
		if user == nil {
			if err := rate.Hit(r, guessKey, badTokenLimit); err != nil {
				return web.Fail(err)
			}
		}
	}
	if user != nil {
		if _, err := rate.Attempt(r, "mcp:user:"+strconv.FormatInt(user.ID, 10), requestsPerMinute, requestsPerHour); err != nil {
			return web.Fail(err)
		}
	}
	if user == nil {
		return web.JSON(map[string]any{
			"error":             "invalid_token",
			"error_description": "Connect with OAuth or a personal token.",
		}).WithStatus(http.StatusUnauthorized).
			WithHeader("WWW-Authenticate", `Bearer resource_metadata="`+resourceMetadataURL(r)+`"`)
	}

	payload, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	var body jsontext.Value
	if err := json.Unmarshal(payload, &body); err != nil {
		return web.JSON(rpcError(nil, parseError, "The body isn't valid JSON.")).WithStatus(http.StatusBadRequest)
	}

	// The caller's address goes on any audit log entry a tool call writes.
	ctx, _ := audit.Tracked(r, user, r.IP())

	if body.Kind() == '[' {
		var batch []jsontext.Value
		if err := json.Unmarshal(body, &batch); err != nil {
			return web.JSON(rpcError(nil, parseError, "The body isn't valid JSON.")).WithStatus(http.StatusBadRequest)
		}

		responses := []any{}
		for _, msg := range batch {
			response, err := handle(ctx, user, msg)
			if err != nil {
				return web.Fail(err)
			}
			if response != nil {
				responses = append(responses, response)
			}
		}
		if len(responses) == 0 {
			return web.NoContent().WithStatus(http.StatusAccepted)
		}

		return web.JSON(responses)
	}

	response, err := handle(ctx, user, body)
	if err != nil {
		return web.Fail(err)
	}
	if response == nil {
		return web.NoContent().WithStatus(http.StatusAccepted)
	}

	return web.JSON(response)
}

// unsupported answers GET and DELETE: the server never opens a stream, so there is nothing to GET,
// and no session to DELETE.
func unsupported(*web.Request) *web.Response {
	return web.Text("Send MCP messages with POST.").WithStatus(http.StatusMethodNotAllowed).WithHeader("Allow", "POST")
}

// protectedResource is the protected resource metadata (RFC 9728), which points MCP clients at
// the authorization server.
func protectedResource(r *web.Request) *web.Response {
	return web.JSON(map[string]any{
		"resource":                 resource(r),
		"authorization_servers":    []string{issuer(r)},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"tradehall"},
		"resource_name":            config.From(r).App.Name,
	})
}

// authorizationServer is the authorization server metadata (RFC 8414).
func authorizationServer(r *web.Request) *web.Response {
	base := issuer(r)

	return web.JSON(map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      []string{"tradehall"},
		"client_id_metadata_document_supported": true,
	})
}

// oauthError is an OAuth error response, such as {"error": "invalid_grant"}.
func oauthError(status int, code, description string) *web.Response {
	return web.JSON(map[string]any{"error": code, "error_description": description}).WithStatus(status)
}

// registerClient is dynamic client registration (RFC 7591) for public clients, which prove
// themselves with PKCE.
func registerClient(r *web.Request) *web.Response {
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	var metadata map[string]any
	if err != nil || json.Unmarshal(payload, &metadata) != nil {
		return oauthError(http.StatusBadRequest, "invalid_client_metadata", "Send JSON.")
	}

	uris := redirectURIs(metadata["redirect_uris"])
	requested, _ := metadata["redirect_uris"].([]any)
	if len(uris) == 0 || len(uris) != len(requested) {
		return oauthError(http.StatusBadRequest, "invalid_redirect_uri", "Redirect URIs must use HTTPS, or HTTP on localhost.")
	}

	name, _ := metadata["client_name"].(string)
	name = string([]rune(name)[:min(len([]rune(name)), 100)])
	if strings.TrimSpace(name) == "" {
		name = "MCP client"
	}

	client, err := registerClientRecord(r, "mcp_"+str.Random(32), name, uris)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"client_id":                  client.ClientID,
		"client_id_issued_at":        client.CreatedAt.Unix(),
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs.V,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	}).WithStatus(http.StatusCreated)
}

// issueToken is the token endpoint: it trades a code (with its PKCE verifier) or a refresh token
// for tokens.
func issueToken(r *web.Request) *web.Response {
	payload, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	params, err := url.ParseQuery(string(payload))
	if err != nil {
		return oauthError(http.StatusBadRequest, "invalid_request", "Send a form.")
	}

	switch params.Get("grant_type") {
	case "authorization_code":
		return exchangeCode(r, params.Get("code"), params.Get("client_id"), params.Get("redirect_uri"), params.Get("code_verifier"))
	case "refresh_token":
		return refresh(r, params.Get("refresh_token"), params.Get("client_id"))
	default:
		return oauthError(http.StatusBadRequest, "unsupported_grant_type", "Use authorization_code or refresh_token.")
	}
}

func exchangeCode(r *web.Request, code, clientID, redirectURI, verifier string) *web.Response {
	invalid := func(description string) *web.Response {
		return oauthError(http.StatusBadRequest, "invalid_grant", description)
	}

	grant, err := model.Query[AuthorizationCode]().WhereEq("code_hash", hash(code)).First(r)
	if db.IsNotFound(err) {
		return invalid("The code is unknown.")
	} else if err != nil {
		return web.Fail(err)
	}
	if grant.UsedAt != nil || !grant.ExpiresAt.After(date.Now(r)) {
		return invalid("The code was already used or has expired.")
	}
	if err := model.Update(r, &grant, db.Values{"used_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}

	if grant.ClientID != clientID || grant.RedirectURI != redirectURI {
		return invalid("The code was issued to another client or redirect URI.")
	}
	if !verifyPKCE(verifier, grant.CodeChallenge) {
		return invalid("The code verifier doesn't match.")
	}

	client, err := findClient(r, clientID)
	if err != nil {
		return web.Fail(err)
	}
	if client == nil {
		return oauthError(http.StatusUnauthorized, "invalid_client", "The client is unknown.")
	}

	return issue(r, grant.UserID, client.ClientID, client.Name)
}

func refresh(r *web.Request, refreshToken, clientID string) *web.Response {
	invalid := oauthError(http.StatusBadRequest, "invalid_grant", "The refresh token isn't valid.")

	token, err := model.Query[AccessToken]().WhereEq("refresh_hash", hash(refreshToken)).First(r)
	if db.IsNotFound(err) {
		return invalid
	} else if err != nil {
		return web.Fail(err)
	}

	expired := token.RefreshExpiresAt == nil || !token.RefreshExpiresAt.After(date.Now(r))
	if token.RevokedAt != nil || expired || token.ClientID == nil || *token.ClientID != clientID {
		return invalid
	}

	// Refresh tokens rotate: the old pair stops working as the new one is issued.
	if err := revoke(r, &token); err != nil {
		return web.Fail(err)
	}

	user, err := model.Find[models.User](r, token.UserID)
	if db.IsNotFound(err) {
		return invalid
	} else if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayConnect(r, &user); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return invalid
	}

	return issue(r, token.UserID, clientID, token.Name)
}

func issue(r *web.Request, userID int64, clientID, clientName string) *web.Response {
	issued, err := forClient(r, userID, clientID, clientName)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"access_token":  issued.accessToken,
		"token_type":    "Bearer",
		"expires_in":    int(accessTTL / time.Second),
		"refresh_token": issued.refreshToken,
		"scope":         "tradehall",
	}).WithHeader("Cache-Control", "no-store")
}

type Authorize struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	State               string `json:"state"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
}

// showAuthorization asks the signed-in staff member whether the MCP client may act as them.
func showAuthorization(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	request, err := r.Query[Authorize]()
	if err != nil {
		return web.Fail(err)
	}

	client, problem, err := checkedClient(r, request.ClientID, request.RedirectURI)
	if err != nil {
		return web.Fail(err)
	}
	if problem != "" {
		return refusal(problem)
	}

	if request.ResponseType != "code" || request.CodeChallenge == "" || request.CodeChallengeMethod != "S256" {
		return web.Redirect(redirectWith(request.RedirectURI,
			[2]string{"error", "invalid_request"},
			[2]string{"error_description", "Use the code flow with an S256 PKCE challenge."},
			[2]string{"state", request.State},
		))
	}

	if allowed, err := mayConnect(r, user); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return refusal("Your account doesn't have permission to connect AI assistants. Ask an owner to add it to your role.")
	}

	return inertia.Render("Mcp/Authorize", inertia.Props{
		"client_name":   client.Name,
		"redirect_host": hostOf(request.RedirectURI),
		"request": map[string]string{
			"client_id":      request.ClientID,
			"redirect_uri":   request.RedirectURI,
			"state":          request.State,
			"code_challenge": request.CodeChallenge,
		},
		"problem": nil,
	})
}

type Decision struct {
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	State         string `json:"state"`
	CodeChallenge string `json:"code_challenge"`
	Approve       bool   `json:"approve"`
}

func (f *Decision) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required),
		rule.Field(&f.RedirectURI, rule.Required),
		rule.Field(&f.CodeChallenge, rule.Required),
	)
}

// storeAuthorization sends the browser back to the client with a code, or with access_denied.
func storeAuthorization(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	decision, err := r.Validate[Decision]()
	if err != nil {
		return web.Fail(err)
	}

	_, problem, err := checkedClient(r, decision.ClientID, decision.RedirectURI)
	if err != nil {
		return web.Fail(err)
	}
	if problem != "" {
		return refusal(problem)
	}

	if !decision.Approve {
		return inertia.Location(redirectWith(decision.RedirectURI, [2]string{"error", "access_denied"}, [2]string{"state", decision.State}))
	}

	if allowed, err := mayConnect(r, user); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusForbidden)
	}

	code := str.Random(48)
	err = model.Create(r, &AuthorizationCode{
		CodeHash:      hash(code),
		ClientID:      decision.ClientID,
		UserID:        user.ID,
		RedirectURI:   decision.RedirectURI,
		CodeChallenge: decision.CodeChallenge,
		ExpiresAt:     date.Now(r).Add(10 * time.Minute),
	})
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Location(redirectWith(decision.RedirectURI, [2]string{"code", code}, [2]string{"state", decision.State}))
}

// checkedClient returns the client if it is known and the redirect URI is one it registered.
// Neither problem may redirect, since the redirect URI can't be trusted.
func checkedClient(r *web.Request, clientID, redirectURI string) (*Client, string, error) {
	client, err := findClient(r, clientID)
	if err != nil {
		return nil, "", err
	}
	if client == nil {
		return nil, "This app isn't registered with Tradehall, so it can't connect.", nil
	}
	if !slices.Contains(client.RedirectURIs.V, redirectURI) {
		return nil, "This app asked to return to an address it didn't register, so it can't connect.", nil
	}

	return client, "", nil
}

func refusal(problem string) *web.Response {
	return inertia.Render("Mcp/Authorize", inertia.Props{
		"client_name":   "",
		"redirect_host": "",
		"request":       nil,
		"problem":       problem,
	})
}

func hostOf(uri string) string {
	parsed, err := url.Parse(uri)
	if err != nil {
		return ""
	}

	return parsed.Host
}

// connections lists the staff member's AI connections: the MCP address, apps connected through
// OAuth, and personal tokens.
func connections(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	tokens, err := model.Query[AccessToken]().WhereEq("user_id", user.ID).WhereNull("revoked_at").OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r)
	live := []AccessToken{}
	for _, token := range tokens {
		if token.ClientID == nil || token.RefreshExpiresAt == nil || token.RefreshExpiresAt.After(now) {
			live = append(live, token)
		}
	}

	return inertia.Render("Mcp/Connections", inertia.Props{"endpoint": resource(r), "connections": live})
}

type NewToken struct {
	Name string `json:"name"`
}

func (f *NewToken) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

// storeConnection makes a personal token and shows it once.
func storeConnection(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[NewToken]()
	if err != nil {
		return web.Fail(err)
	}

	_, secret, err := Personal(r, user, input.Name)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "token", secret)

	return web.Redirect("/settings/connections")
}

// destroyConnection disconnects an app or revokes a personal token. Revoking one OAuth token ends
// the app's connection, since its refresh token stops working too.
func destroyConnection(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	id, err := r.PathInt("token")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	token, err := model.Find[AccessToken](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if token.UserID != user.ID {
		return web.Abort(http.StatusNotFound)
	}

	if token.ClientID != nil {
		_, err := model.Query[AccessToken]().
			WhereEq("user_id", user.ID).
			WhereEq("client_id", *token.ClientID).
			WhereNull("revoked_at").
			Update(r, db.Values{"revoked_at": date.Now(r)})
		if err != nil {
			return web.Fail(err)
		}
	}
	if err := revoke(r, &token); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Disconnected.")

	return web.Redirect("/settings/connections")
}
