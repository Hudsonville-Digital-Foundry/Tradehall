package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// Client is a read-only client for the Cloudflare API. It goes through Laravel's HTTP client, so
// tests fake Cloudflare with httpclienttest.

const apiBase = "https://api.cloudflare.com/client/v4"

type Client struct {
	Token string
}

// envelope is Cloudflare's response wrapper.
type envelope[T any] struct {
	Success    bool      `json:"success"`
	Errors     []cfError `json:"errors"`
	Result     T         `json:"result"`
	ResultInfo struct {
		Page       int    `json:"page"`
		TotalPages int    `json:"total_pages"`
		Cursor     string `json:"cursor"`
	} `json:"result_info"`
}

type cfError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Refused is a request Cloudflare answered with an error.
type Refused struct {
	Status  int
	Message string
}

func (e *Refused) Error() string {
	return e.Message
}

// Forbidden says whether the token lacks the permission the request needed.
func (e *Refused) Forbidden() bool {
	return e.Status == http.StatusForbidden || e.Status == http.StatusUnauthorized
}

func call[T any](ctx context.Context, c Client, path string, query url.Values) (envelope[T], error) {
	var out envelope[T]
	response, err := httpclient.Token(c.Token).Timeout(30*time.Second).Query(query).Get(ctx, apiBase+path)
	if err != nil {
		return out, fmt.Errorf("couldn't reach Cloudflare: %w", err)
	}
	out, err = response.JSON[envelope[T]]()
	if err != nil && response.Successful() {
		return out, fmt.Errorf("Cloudflare sent a response Tradehall couldn't read: %w", err)
	}
	if !response.Successful() || !out.Success {
		messages := []string{}
		for _, e := range out.Errors {
			messages = append(messages, e.Message)
		}
		message := strings.Join(messages, "; ")
		if message == "" {
			message = fmt.Sprintf("Cloudflare answered %d.", response.Status)
		}

		return out, &Refused{Status: response.Status, Message: message}
	}

	return out, nil
}

// AccountRef is the account a zone or token belongs to.
type AccountRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Accounts lists the accounts the token reaches.
func (c Client) Accounts(ctx context.Context) ([]Account, error) {
	found := []Account{}
	for page := 1; page <= 20; page++ {
		res, err := call[[]AccountRef](ctx, c, "/accounts", url.Values{"per_page": {"50"}, "page": {strconv.Itoa(page)}})
		if err != nil {
			return nil, err
		}
		for _, account := range res.Result {
			found = append(found, Account{ID: account.ID, Name: account.Name})
		}
		if len(res.Result) == 0 || page >= res.ResultInfo.TotalPages {
			break
		}
	}

	return found, nil
}

// Account reads one account's name.
func (c Client) Account(ctx context.Context, id string) (Account, error) {
	res, err := call[AccountRef](ctx, c, "/accounts/"+url.PathEscape(id), nil)
	if err != nil {
		return Account{}, err
	}

	return Account{ID: res.Result.ID, Name: res.Result.Name}, nil
}

// FirstZone reads one of an account's zones, if the token reaches any.
func (c Client) FirstZone(ctx context.Context, accountID string) (*Zone, error) {
	res, err := call[[]Zone](ctx, c, "/zones", url.Values{"account.id": {accountID}, "per_page": {"5"}})
	if err != nil || len(res.Result) == 0 {
		return nil, err
	}

	return &res.Result[0], nil
}

// ReadsRegistrar says whether the token can read an account's registrations, by reading one.
func (c Client) ReadsRegistrar(ctx context.Context, accountID string) error {
	_, err := call[[]Registration](ctx, c, "/accounts/"+url.PathEscape(accountID)+"/registrar/registrations", url.Values{"per_page": {"1"}})

	return err
}

// Active says whether Cloudflare accepts the token. A user token verifies at /user/tokens/verify
// and an account-owned token only at its account's, so both are asked when the account is known.
func (c Client) Active(ctx context.Context, accountID string) bool {
	paths := []string{"/user/tokens/verify"}
	if accountID != "" {
		paths = append(paths, "/accounts/"+url.PathEscape(accountID)+"/tokens/verify")
	}
	for _, path := range paths {
		res, err := call[struct {
			Status string `json:"status"`
		}](ctx, c, path, nil)
		if err == nil && res.Result.Status == "active" {
			return true
		}
	}

	return false
}

// Registration is a domain in Cloudflare Registrar, from the Registrar API (beta).
type Registration struct {
	DomainName  string     `json:"domain_name"`
	Status      string     `json:"status"`
	CreatedAt   *time.Time `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
	AutoRenew   bool       `json:"auto_renew"`
	Locked      bool       `json:"locked"`
	PrivacyMode string     `json:"privacy_mode"`
}

// registrationsPerPage is the most the Registrar API returns at once; it refuses a larger per_page.
const registrationsPerPage = 50

// Registrations lists every domain registered in an account, following the cursor.
func (c Client) Registrations(ctx context.Context, accountID string) ([]Registration, error) {
	found := []Registration{}
	cursor := ""
	for range 200 {
		query := url.Values{"per_page": {strconv.Itoa(registrationsPerPage)}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		res, err := call[[]Registration](ctx, c, "/accounts/"+url.PathEscape(accountID)+"/registrar/registrations", query)
		if err != nil {
			return nil, err
		}
		found = append(found, res.Result...)
		if res.ResultInfo.Cursor == "" || res.ResultInfo.Cursor == cursor || len(res.Result) == 0 {
			break
		}
		cursor = res.ResultInfo.Cursor
	}

	return found, nil
}

type Zone struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Status            string     `json:"status"`
	NameServers       []string   `json:"name_servers"`
	OriginalRegistrar *string    `json:"original_registrar"`
	Account           AccountRef `json:"account"`
	Plan              struct {
		Name string `json:"name"`
	} `json:"plan"`
}

// Zones lists an account's DNS zones, or every zone the token reaches when accountID is empty.
func (c Client) Zones(ctx context.Context, accountID string) ([]Zone, error) {
	found := []Zone{}
	for page := 1; page <= 100; page++ {
		query := url.Values{"per_page": {"50"}, "page": {strconv.Itoa(page)}}
		if accountID != "" {
			query.Set("account.id", accountID)
		}
		res, err := call[[]Zone](ctx, c, "/zones", query)
		if err != nil {
			return nil, err
		}
		found = append(found, res.Result...)
		if len(res.Result) == 0 || page >= res.ResultInfo.TotalPages {
			break
		}
	}

	return found, nil
}

// SSLMode reads a zone's SSL/TLS encryption mode: off, flexible, full, or strict.
func (c Client) SSLMode(ctx context.Context, zoneID string) (string, error) {
	res, err := call[struct {
		Value string `json:"value"`
	}](ctx, c, "/zones/"+url.PathEscape(zoneID)+"/settings/ssl", nil)

	return res.Result.Value, err
}

// DNSSEC reads whether DNSSEC is on for a zone.
func (c Client) DNSSEC(ctx context.Context, zoneID string) (string, error) {
	res, err := call[struct {
		Status string `json:"status"`
	}](ctx, c, "/zones/"+url.PathEscape(zoneID)+"/dnssec", nil)

	return res.Result.Status, err
}

// Records lists a zone's DNS records, up to 1,000.
func (c Client) Records(ctx context.Context, zoneID string) ([]DNSRecord, error) {
	found := []DNSRecord{}
	for page := 1; page <= 2; page++ {
		res, err := call[[]DNSRecord](ctx, c, "/zones/"+url.PathEscape(zoneID)+"/dns_records", url.Values{"per_page": {"500"}, "page": {strconv.Itoa(page)}})
		if err != nil {
			return nil, err
		}
		found = append(found, res.Result...)
		if len(res.Result) == 0 || page >= res.ResultInfo.TotalPages {
			break
		}
	}

	return found, nil
}

// Account is a Cloudflare account a connection reaches.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DNSRecord is one record in a zone.
type DNSRecord struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl"`
}

type graphQLError struct {
	Message string `json:"message"`
}

// GraphQL runs a query against Cloudflare's GraphQL Analytics API and decodes its data into T.
// Cloudflare answers 200 with errors for a query the token may not run, which comes back as a
// *Refused that says Forbidden.
func GraphQL[T any](ctx context.Context, c Client, query string, variables map[string]any) (T, error) {
	type answer struct {
		Data   T              `json:"data"`
		Errors []graphQLError `json:"errors"`
	}
	var out answer
	response, err := httpclient.Token(c.Token).Timeout(30*time.Second).
		JSON(map[string]any{"query": query, "variables": variables}).Post(ctx, apiBase+"/graphql")
	if err != nil {
		return out.Data, fmt.Errorf("couldn't reach Cloudflare: %w", err)
	}
	if !response.Successful() {
		return out.Data, &Refused{Status: response.Status, Message: fmt.Sprintf("Cloudflare answered %d.", response.Status)}
	}
	out, err = response.JSON[answer]()
	if err != nil {
		return out.Data, fmt.Errorf("Cloudflare sent a response Tradehall couldn't read: %w", err)
	}
	if len(out.Errors) > 0 {
		messages := make([]string, len(out.Errors))
		status := http.StatusBadRequest
		for i, e := range out.Errors {
			messages[i] = e.Message
			lower := strings.ToLower(e.Message)
			if strings.Contains(lower, "not authorized") || strings.Contains(lower, "does not have access") || strings.Contains(lower, "permission") {
				status = http.StatusForbidden
			}
		}

		return out.Data, &Refused{Status: status, Message: strings.Join(messages, "; ")}
	}

	return out.Data, nil
}

// ZonesNamed finds the zone with exactly this name, in one account or any the token reaches.
func (c Client) ZonesNamed(ctx context.Context, name, accountID string) ([]Zone, error) {
	query := url.Values{"name": {name}, "per_page": {"5"}}
	if accountID != "" {
		query.Set("account.id", accountID)
	}
	res, err := call[[]Zone](ctx, c, "/zones", query)

	return res.Result, err
}
