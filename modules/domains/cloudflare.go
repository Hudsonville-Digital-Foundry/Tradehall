package domains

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

// A thin read-only client for the Cloudflare endpoints the module reads. It goes through Laravel's
// HTTP client, so tests fake Cloudflare with httpclienttest.

const apiBase = "https://api.cloudflare.com/client/v4"

type cloudflare struct {
	token string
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

func call[T any](ctx context.Context, c cloudflare, path string, query url.Values) (envelope[T], error) {
	var out envelope[T]
	response, err := httpclient.Token(c.token).Timeout(30*time.Second).Query(query).Get(ctx, apiBase+path)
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

type cfAccount struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// accounts lists the accounts the token reaches.
func (c cloudflare) accounts(ctx context.Context) ([]Account, error) {
	found := []Account{}
	for page := 1; page <= 20; page++ {
		res, err := call[[]cfAccount](ctx, c, "/accounts", url.Values{"per_page": {"50"}, "page": {strconv.Itoa(page)}})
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

// account reads one account's name.
func (c cloudflare) account(ctx context.Context, id string) (Account, error) {
	res, err := call[cfAccount](ctx, c, "/accounts/"+url.PathEscape(id), nil)
	if err != nil {
		return Account{}, err
	}

	return Account{ID: res.Result.ID, Name: res.Result.Name}, nil
}

// firstZone reads one of an account's zones, if the token reaches any.
func (c cloudflare) firstZone(ctx context.Context, accountID string) (*zone, error) {
	res, err := call[[]zone](ctx, c, "/zones", url.Values{"account.id": {accountID}, "per_page": {"5"}})
	if err != nil || len(res.Result) == 0 {
		return nil, err
	}

	return &res.Result[0], nil
}

// readsRegistrar says whether the token can read an account's registrations, by reading one.
func (c cloudflare) readsRegistrar(ctx context.Context, accountID string) error {
	_, err := call[[]registration](ctx, c, "/accounts/"+url.PathEscape(accountID)+"/registrar/registrations", url.Values{"per_page": {"1"}})

	return err
}

// active says whether Cloudflare accepts the token. A user token verifies at /user/tokens/verify
// and an account-owned token only at its account's, so both are asked when the account is known.
func (c cloudflare) active(ctx context.Context, accountID string) bool {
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

// registration is a domain in Cloudflare Registrar, from the Registrar API (beta).
type registration struct {
	DomainName  string     `json:"domain_name"`
	Status      string     `json:"status"`
	CreatedAt   *time.Time `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
	AutoRenew   bool       `json:"auto_renew"`
	Locked      bool       `json:"locked"`
	PrivacyMode string     `json:"privacy_mode"`
}

// registrations lists every domain registered in an account, following the cursor.
func (c cloudflare) registrations(ctx context.Context, accountID string) ([]registration, error) {
	found := []registration{}
	cursor := ""
	for range 100 {
		query := url.Values{"per_page": {"100"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		res, err := call[[]registration](ctx, c, "/accounts/"+url.PathEscape(accountID)+"/registrar/registrations", query)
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

type zone struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Status            string    `json:"status"`
	NameServers       []string  `json:"name_servers"`
	OriginalRegistrar *string   `json:"original_registrar"`
	Account           cfAccount `json:"account"`
	Plan              struct {
		Name string `json:"name"`
	} `json:"plan"`
}

// zones lists an account's DNS zones, or every zone the token reaches when accountID is empty.
func (c cloudflare) zones(ctx context.Context, accountID string) ([]zone, error) {
	found := []zone{}
	for page := 1; page <= 100; page++ {
		query := url.Values{"per_page": {"50"}, "page": {strconv.Itoa(page)}}
		if accountID != "" {
			query.Set("account.id", accountID)
		}
		res, err := call[[]zone](ctx, c, "/zones", query)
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

// sslMode reads a zone's SSL/TLS encryption mode: off, flexible, full, or strict.
func (c cloudflare) sslMode(ctx context.Context, zoneID string) (string, error) {
	res, err := call[struct {
		Value string `json:"value"`
	}](ctx, c, "/zones/"+url.PathEscape(zoneID)+"/settings/ssl", nil)

	return res.Result.Value, err
}

// dnssec reads whether DNSSEC is on for a zone.
func (c cloudflare) dnssec(ctx context.Context, zoneID string) (string, error) {
	res, err := call[struct {
		Status string `json:"status"`
	}](ctx, c, "/zones/"+url.PathEscape(zoneID)+"/dnssec", nil)

	return res.Result.Status, err
}

// records lists a zone's DNS records, up to 1,000.
func (c cloudflare) records(ctx context.Context, zoneID string) ([]Record, error) {
	found := []Record{}
	for page := 1; page <= 2; page++ {
		res, err := call[[]Record](ctx, c, "/zones/"+url.PathEscape(zoneID)+"/dns_records", url.Values{"per_page": {"500"}, "page": {strconv.Itoa(page)}})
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
