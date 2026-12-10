package shopify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
)

// APIVersion is the Admin API version Tradehall reads. ShopifyQL needs 2025-10 or later.
const APIVersion = "2026-10"

// Scopes are what the store's app must be allowed. ShopifyQL's sales figures need read_reports.
const Scopes = "read_reports"

// shopPattern matches a store's permanent myshopify.com domain.
var shopPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.myshopify\.com$`)

// NormalizeShop turns what someone typed, such as https://TCB.myshopify.com/admin, into the
// store's domain, or "" when it isn't a myshopify.com domain.
func NormalizeShop(input string) string {
	shop := strings.ToLower(strings.TrimSpace(input))
	shop = strings.TrimPrefix(strings.TrimPrefix(shop, "https://"), "http://")
	shop, _, _ = strings.Cut(shop, "/")
	if !shopPattern.MatchString(shop) {
		return ""
	}

	return shop
}

// Refused is an answer from Shopify that says no, such as an unknown token or a missing scope.
type Refused struct {
	Status  int
	Message string
}

func (e *Refused) Error() string {
	return e.Message
}

// AuthorizeURL is where a person approves the store's app, after which Shopify sends them to
// the callback with a code.
func AuthorizeURL(store Store, redirect, state string) string {
	query := url.Values{
		"client_id":    {store.AppClientID},
		"scope":        {Scopes},
		"redirect_uri": {redirect},
		"state":        {state},
	}

	return "https://" + store.Shop + "/admin/oauth/authorize?" + query.Encode()
}

// Signed says whether Shopify signed the query with the store's app secret.
func Signed(query url.Values, secret string) bool {
	given := query.Get("hmac")
	if given == "" || secret == "" {
		return false
	}
	keys := []string{}
	for key := range query {
		if key != "hmac" && key != "signature" {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = key + "=" + strings.Join(query[key], ",")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join(parts, "&")))

	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(given))
}

type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
}

// Exchange trades the code Shopify sent to the callback for an expiring offline token, and saves it.
func Exchange(ctx context.Context, store Store, code string) (Store, error) {
	secret, err := crypt.DecryptString(ctx, store.AppSecret)
	if err != nil {
		return store, err
	}

	return requestToken(ctx, store, url.Values{
		"client_id": {store.AppClientID}, "client_secret": {secret}, "code": {code}, "expiring": {"1"},
	})
}

// refresh swaps the store's refresh token for a new pair. Shopify's tokens last an hour.
func refresh(ctx context.Context, store Store) (Store, error) {
	if store.RefreshToken == nil {
		return store, &Refused{Message: "the store has no refresh token: connect it again"}
	}
	secret, err := crypt.DecryptString(ctx, store.AppSecret)
	if err != nil {
		return store, err
	}
	token, err := crypt.DecryptString(ctx, *store.RefreshToken)
	if err != nil {
		return store, err
	}

	return requestToken(ctx, store, url.Values{
		"client_id": {store.AppClientID}, "client_secret": {secret}, "grant_type": {"refresh_token"}, "refresh_token": {token},
	})
}

func requestToken(ctx context.Context, store Store, form url.Values) (Store, error) {
	response, err := httpclient.Form(form).Timeout(30*time.Second).Post(ctx, "https://"+store.Shop+"/admin/oauth/access_token")
	if err != nil {
		return store, fmt.Errorf("couldn't reach Shopify: %w", err)
	}
	answer, _ := response.JSON[tokenAnswer]()
	if !response.Successful() || answer.AccessToken == "" {
		message := answer.Description
		if message == "" {
			message = answer.Error
		}
		if message == "" {
			message = fmt.Sprintf("Shopify answered %d when Tradehall asked for a token.", response.Status)
		}
		return store, &Refused{Status: response.Status, Message: message}
	}

	return saveToken(ctx, store, answer)
}

func saveToken(ctx context.Context, store Store, answer tokenAnswer) (Store, error) {
	access, err := crypt.EncryptString(ctx, answer.AccessToken)
	if err != nil {
		return store, err
	}
	now := date.Now(ctx)
	values := db.Values{"access_token": access, "last_error": nil, "updated_at": now}
	store.AccessToken = &access
	store.LastError = nil
	if answer.RefreshToken != "" {
		refreshToken, err := crypt.EncryptString(ctx, answer.RefreshToken)
		if err != nil {
			return store, err
		}
		values["refresh_token"], store.RefreshToken = refreshToken, &refreshToken
	}
	if answer.ExpiresIn > 0 {
		expires := now.Add(time.Duration(answer.ExpiresIn) * time.Second)
		values["token_expires_at"], store.TokenExpiresAt = expires, &expires
	} else {
		values["token_expires_at"], store.TokenExpiresAt = nil, nil
	}
	if answer.Scope != "" {
		values["scopes"], store.Scopes = answer.Scope, &answer.Scope
	}
	if store.ConnectedAt == nil {
		values["connected_at"], store.ConnectedAt = now, &now
	}
	_, err = db.Table("shopify_stores").WhereEq("id", store.ID).Update(ctx, values)

	return store, err
}

// token is a live access token for the store, refreshed first when it's about to expire.
func token(ctx context.Context, store Store) (Store, string, error) {
	if !store.Connected() {
		return store, "", &Refused{Message: "the store's app isn't connected yet"}
	}
	if store.TokenExpiresAt != nil && date.Now(ctx).Add(5*time.Minute).After(*store.TokenExpiresAt) {
		var err error
		if store, err = refresh(ctx, store); err != nil {
			return store, "", err
		}
	}
	plain, err := crypt.DecryptString(ctx, *store.AccessToken)

	return store, plain, err
}

type graphQLAnswer[T any] struct {
	Data   T `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// GraphQL runs a query against the store's Admin API.
func GraphQL[T any](ctx context.Context, store Store, query string, variables map[string]any) (Store, T, error) {
	var out T
	store, plain, err := token(ctx, store)
	if err != nil {
		return store, out, err
	}
	endpoint := "https://" + store.Shop + "/admin/api/" + APIVersion + "/graphql.json"
	response, err := httpclient.Header("X-Shopify-Access-Token", plain).Timeout(60*time.Second).
		JSON(map[string]any{"query": query, "variables": variables}).Post(ctx, endpoint)
	if err != nil {
		return store, out, fmt.Errorf("couldn't reach Shopify: %w", err)
	}
	answer, err := response.JSON[graphQLAnswer[T]]()
	if !response.Successful() {
		message := fmt.Sprintf("Shopify answered %d.", response.Status)
		if response.Status == 401 {
			message = "Shopify no longer accepts the store's token: the app may have been uninstalled. Connect it again."
		}
		return store, out, &Refused{Status: response.Status, Message: message}
	}
	if err != nil {
		return store, out, fmt.Errorf("Shopify sent a response Tradehall couldn't read: %w", err)
	}
	if len(answer.Errors) > 0 {
		messages := make([]string, len(answer.Errors))
		for i, e := range answer.Errors {
			messages[i] = e.Message
		}
		message := strings.Join(messages, "; ")
		if strings.Contains(message, "protected customer data") {
			message = needsCustomerData
		}
		return store, out, &Refused{Status: response.Status, Message: message}
	}

	return store, answer.Data, nil
}

// needsCustomerData explains Shopify's refusal when the app hasn't asked for protected customer
// data. ShopifyQL's sales report needs it even though Tradehall only reads totals.
const needsCustomerData = "Shopify's sales report needs the app to have protected customer data access, even though Tradehall " +
	"only reads totals. In the Dev Dashboard open the app, then Settings > Access requests > Protected customer data access > " +
	"Manage, select name, email, phone, and address, and request access (custom apps get it right away). Then read sales again."

// IsRefused says whether Shopify said no, rather than being unreachable.
func IsRefused(err error) bool {
	var refused *Refused

	return errors.As(err, &refused)
}
