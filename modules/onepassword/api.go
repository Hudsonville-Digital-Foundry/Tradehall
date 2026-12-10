package onepassword

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/httpclient"
)

// userAgent names Tradehall to 1Password, which asks integrations to identify themselves.
const userAgent = "Tradehall/1"

// APIError is a refusal from the 1Password API, with the code it gave.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	switch {
	case e.Status == 401 || e.Code == "invalid_client":
		return "1Password didn't accept the client ID and secret; check them against the OAuth application, or rotate the secret and paste the new one"
	case e.Code == "permission_denied" && e.Message == "account_uuid_mismatch":
		return "the account ID doesn't belong to the account the OAuth application was made in"
	case e.Code == "permission_denied":
		return fmt.Sprintf("1Password refused (%s); the OAuth application needs the View users scope, so make a new one with it", e.Message)
	case e.Status == 429:
		return "1Password asked Tradehall to slow down; try again in a minute"
	case e.Message != "":
		return fmt.Sprintf("1Password answered %d: %s", e.Status, e.Message)
	}

	return fmt.Sprintf("1Password answered %d", e.Status)
}

// token gets a 15-minute access token with the account's OAuth application.
func token(ctx context.Context, account Account) (string, error) {
	secret, err := crypt.DecryptString(ctx, deref(account.ClientSecret))
	if err != nil {
		return "", fmt.Errorf("the saved client secret can't be read; paste it again: %w", err)
	}
	response, err := httpclient.Timeout(20*time.Second).BasicAuth(*account.OAuthClientID, secret).Header("User-Agent", userAgent).
		Form(url.Values{"grant_type": {"client_credentials"}}).Post(ctx, regions[account.Region]+"/v1/oauth/token")
	if err != nil {
		return "", fmt.Errorf("couldn't reach 1Password: %w", err)
	}
	var answer struct {
		AccessToken      string `json:"access_token"`
		Scope            string `json:"scope"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal([]byte(response.Body), &answer)
	if !response.Successful() || answer.AccessToken == "" {
		return "", &APIError{Status: response.Status, Code: answer.Error, Message: answer.ErrorDescription}
	}

	return answer.AccessToken, nil
}

// apiUser is a user as the Users API lists them.
type apiUser struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	State       string `json:"state"`
	CreateTime  string `json:"create_time"`
}

// listUsers reads every active and suspended user in the account.
func listUsers(ctx context.Context, account Account, bearer string) ([]apiUser, error) {
	base := regions[account.Region] + "/v1/accounts/" + url.PathEscape(*account.AccountUUID) + "/users"
	users := []apiUser{}
	next := ""
	for range 100 {
		query := url.Values{"max_page_size": {"1000"}}
		if next != "" {
			query.Set("page_token", next)
		}
		response, err := httpclient.Token(bearer).Header("User-Agent", userAgent).Timeout(30*time.Second).Get(ctx, base+"?"+query.Encode())
		if err != nil {
			return nil, fmt.Errorf("couldn't reach 1Password: %w", err)
		}
		if !response.Successful() {
			refused := &APIError{Status: response.Status}
			var answer struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if json.Unmarshal([]byte(response.Body), &answer) == nil {
				refused.Code, refused.Message = answer.Code, answer.Message
			}
			return nil, refused
		}
		var page struct {
			Results       []apiUser `json:"results"`
			NextPageToken string    `json:"next_page_token"`
		}
		if err := json.Unmarshal([]byte(response.Body), &page); err != nil {
			return nil, fmt.Errorf("1Password sent a list Tradehall couldn't read: %w", err)
		}
		users = append(users, page.Results...)
		if next = page.NextPageToken; next == "" {
			break
		}
	}

	return users, nil
}
