package mcp

// OAuth 2.1 for MCP clients: authorization code with PKCE, dynamic client registration, and client
// ID metadata documents, as the MCP authorization spec asks of a server.
//
// Tradehall is both the authorization server and the protected resource, so the issuer is the
// application's own URL.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/netguard"
)

func issuer(ctx context.Context) string {
	return strings.TrimSuffix(urls.To(ctx, "/"), "/")
}

func resource(ctx context.Context) string {
	return issuer(ctx) + "/mcp"
}

func resourceMetadataURL(ctx context.Context) string {
	return issuer(ctx) + "/.well-known/oauth-protected-resource"
}

// verifyPKCE reports whether the verifier hashes to the challenge (S256, the only method offered).
func verifyPKCE(verifier, challenge string) bool {
	return verifier != "" && PKCEChallenge(verifier) == challenge
}

func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// acceptableRedirect requires HTTPS, except on the local machine where desktop clients listen.
func acceptableRedirect(uri string) bool {
	parsed, err := url.Parse(uri)
	if err != nil || strings.Contains(uri, "#") {
		return false
	}

	switch parsed.Scheme {
	case "https":
		return parsed.Hostname() != ""
	case "http":
		host := parsed.Hostname()
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}

	return false
}

func redirectURIs(value any) []string {
	uris := []string{}
	list, _ := value.([]any)
	for _, entry := range list {
		if uri, ok := entry.(string); ok && acceptableRedirect(uri) {
			uris = append(uris, uri)
		}
	}

	return uris
}

// findClient returns the client behind a client_id: one that registered here, or one whose ID is
// the HTTPS URL of its metadata document, which is fetched and remembered. It returns nil for an
// unknown client.
func findClient(ctx context.Context, clientID string) (*Client, error) {
	client, err := model.Query[Client]().WhereEq("client_id", clientID).First(ctx)
	if err == nil {
		return &client, nil
	} else if !db.IsNotFound(err) {
		return nil, err
	}

	if !strings.HasPrefix(clientID, "https://") {
		return nil, nil
	}

	response, err := httpclient.Timeout(5*time.Second).Transport(netguard.Shared()).Get(ctx, clientID)
	if err != nil || !response.Successful() {
		return nil, nil
	}
	document, err := response.JSON[map[string]any]()
	if err != nil || document["client_id"] != clientID {
		return nil, nil
	}

	uris := redirectURIs(document["redirect_uris"])
	if len(uris) == 0 {
		return nil, nil
	}
	name, _ := document["client_name"].(string)
	if name == "" {
		name = clientID
	}

	client, err = registerClientRecord(ctx, clientID, name, uris)

	return &client, err
}

func registerClientRecord(ctx context.Context, clientID, name string, uris []string) (Client, error) {
	client := Client{ClientID: clientID, Name: name, RedirectURIs: db.NewJSON(uris)}

	return client, model.Create(ctx, &client)
}

// redirectWith adds the code (or error) and state to the client's redirect URI.
func redirectWith(redirectURI string, params ...[2]string) string {
	query := url.Values{}
	for _, param := range params {
		if param[1] != "" {
			query.Add(param[0], param[1])
		}
	}

	separator := "?"
	if strings.Contains(redirectURI, "?") {
		separator = "&"
	}

	return redirectURI + separator + query.Encode()
}
