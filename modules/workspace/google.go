package workspace

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"tradehall/core/integrations"
	"tradehall/core/settings"
)

const (
	accountSetting = "workspace.service_account"
	tokenURL       = "https://oauth2.googleapis.com/token"
	directoryBase  = "https://admin.googleapis.com/admin/directory/v1"
	licensingBase  = "https://licensing.googleapis.com/apps/licensing/v1"
	// workspaceProduct is the License Manager product that holds the Workspace editions.
	workspaceProduct = "Google-Apps"
)

// Scopes are what each client's Admin console must allow the service account, in delegation.
// Google has no read-only scope for License Manager, but Tradehall only reads through it.
var Scopes = []struct{ Name, Use string }{
	{"https://www.googleapis.com/auth/admin.directory.user.readonly", "Users, whether each is suspended or an admin, and their 2-Step Verification"},
	{"https://www.googleapis.com/auth/apps.licensing", "Which Workspace license each user holds"},
}

func scopeList() string {
	names := make([]string, len(Scopes))
	for i, s := range Scopes {
		names[i] = s.Name
	}

	return strings.Join(names, ",")
}

// ServiceAccount is the Google Cloud service account Tradehall reads client accounts through.
type ServiceAccount struct {
	ClientEmail string `json:"client_email"`
	// ClientID is the number an admin pastes into domain-wide delegation.
	ClientID  string `json:"client_id"`
	ProjectID string `json:"project_id"`
	KeyID     string `json:"private_key_id"`
	// PrivateKey is the PEM key, encrypted with APP_KEY when saved.
	PrivateKey string `json:"private_key"`
}

// keyFile is the JSON key file Google hands out for a service account.
type keyFile struct {
	Type string `json:"type"`
	ServiceAccount
}

// parseKey reads a pasted service account key file.
func parseKey(text string) (ServiceAccount, error) {
	var file keyFile
	if err := json.Unmarshal([]byte(text), &file); err != nil {
		return ServiceAccount{}, errors.New("that isn't a service account key file; paste the whole JSON file Google downloaded")
	}
	if file.Type != "service_account" || file.ClientEmail == "" || file.ClientID == "" || file.PrivateKey == "" {
		return ServiceAccount{}, errors.New("that JSON isn't a service account key; create a JSON key on the service account and paste it")
	}
	if _, err := rsaKey(file.PrivateKey); err != nil {
		return ServiceAccount{}, err
	}

	return file.ServiceAccount, nil
}

func rsaKey(text string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("the key file's private key isn't readable")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if key, err1 := x509.ParsePKCS1PrivateKey(block.Bytes); err1 == nil {
			return key, nil
		}
		return nil, errors.New("the key file's private key isn't readable")
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("the key file's private key isn't an RSA key")
	}

	return key, nil
}

// savedAccount is the connected service account with its key decrypted, or false when none is.
func savedAccount(ctx context.Context) (ServiceAccount, bool, error) {
	account, ok, err := settings.Get[ServiceAccount](ctx, accountSetting)
	if err != nil || !ok || account.ClientEmail == "" {
		return ServiceAccount{}, false, err
	}
	key, err := crypt.DecryptString(ctx, account.PrivateKey)
	if err != nil {
		return ServiceAccount{}, false, fmt.Errorf("the saved Google service account key no longer decrypts (was APP_KEY changed?): %w", err)
	}
	account.PrivateKey = key

	return account, true, nil
}

// ErrNoAccount is returned when no service account is connected on Settings > Integrations.
var ErrNoAccount = errors.New("connect the Google Workspace service account on Settings > Integrations first")

// GoogleError is what Google refused, with the status it answered.
type GoogleError struct {
	Status  int
	Code    string
	Message string
}

func (e *GoogleError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("Google answered %d (%s): %s", e.Status, e.Code, e.Message)
	}

	return fmt.Sprintf("Google answered %d: %s", e.Status, e.Message)
}

// NotDelegated says the client's Admin console hasn't allowed the service account the scopes.
func (e *GoogleError) NotDelegated() bool {
	return e.Code == "unauthorized_client"
}

// signed is a JWT signed with the service account's key.
func signed(account ServiceAccount, claims map[string]any) (string, error) {
	key, err := rsaKey(account.PrivateKey)
	if err != nil {
		return "", err
	}
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": account.KeyID})
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
	sum := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}

	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

type tokenAnswer struct {
	AccessToken      string `json:"access_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// token gets an access token for the service account. With subject set it acts as that admin of
// a client's account, which works only once the account's Admin console delegates the scopes.
func token(ctx context.Context, account ServiceAccount, subject string) (string, error) {
	now := date.Now(ctx).Unix()
	claims := map[string]any{
		"iss": account.ClientEmail, "scope": strings.ReplaceAll(scopeList(), ",", " "), "aud": tokenURL,
		"iat": now, "exp": now + 3600,
	}
	if subject != "" {
		claims["sub"] = subject
	}
	assertion, err := signed(account, claims)
	if err != nil {
		return "", err
	}
	response, err := httpclient.Timeout(20*time.Second).Form(url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion},
	}).Post(ctx, tokenURL)
	if err != nil {
		return "", fmt.Errorf("couldn't reach Google: %w", err)
	}
	answer, err := response.JSON[tokenAnswer]()
	if err != nil || (!response.Successful() && answer.Error == "") {
		return "", &GoogleError{Status: response.Status, Message: "Google sent a sign-in answer Tradehall couldn't read."}
	}
	if !response.Successful() {
		return "", &GoogleError{Status: response.Status, Code: answer.Error, Message: answer.ErrorDescription}
	}

	return answer.AccessToken, nil
}

type apiError struct {
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

// pages reads every page of a Google list, calling read with each page's body.
func pages(ctx context.Context, bearer, base string, query url.Values, read func([]byte) (string, error)) error {
	next := ""
	for page := 0; page < 100; page++ {
		if next != "" {
			query.Set("pageToken", next)
		}
		response, err := httpclient.Token(bearer).Timeout(30*time.Second).Get(ctx, base+"?"+query.Encode())
		if err != nil {
			return fmt.Errorf("couldn't reach Google: %w", err)
		}
		if !response.Successful() {
			refused := &GoogleError{Status: response.Status, Message: "the request was refused"}
			if answer, err := response.JSON[apiError](); err == nil && answer.Error != nil {
				refused.Code, refused.Message = answer.Error.Status, answer.Error.Message
			}
			return refused
		}
		if next, err = read([]byte(response.Body)); err != nil {
			return fmt.Errorf("Google sent a response Tradehall couldn't read: %w", err)
		}
		if next == "" {
			return nil
		}
	}

	return nil
}

type googleUser struct {
	ID           string `json:"id"`
	PrimaryEmail string `json:"primaryEmail"`
	Name         struct {
		FullName string `json:"fullName"`
	} `json:"name"`
	Suspended  bool   `json:"suspended"`
	Archived   bool   `json:"archived"`
	IsAdmin    bool   `json:"isAdmin"`
	Enrolled   bool   `json:"isEnrolledIn2Sv"`
	Enforced   bool   `json:"isEnforcedIn2Sv"`
	LastLogin  string `json:"lastLoginTime"`
	CustomerID string `json:"customerId"`
}

// listUsers reads every user in the account the admin belongs to.
func listUsers(ctx context.Context, bearer string) ([]googleUser, error) {
	found := []googleUser{}
	query := url.Values{"customer": {"my_customer"}, "maxResults": {"500"}, "orderBy": {"email"}}
	err := pages(ctx, bearer, directoryBase+"/users", query, func(body []byte) (string, error) {
		var page struct {
			Users []googleUser `json:"users"`
			Next  string       `json:"nextPageToken"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return "", err
		}
		found = append(found, page.Users...)
		return page.Next, nil
	})

	return found, err
}

type assignment struct {
	UserID  string `json:"userId"`
	SKUID   string `json:"skuId"`
	SKUName string `json:"skuName"`
}

// listAssignments reads which Workspace license each user holds.
func listAssignments(ctx context.Context, bearer, customer string) ([]assignment, error) {
	found := []assignment{}
	query := url.Values{"customerId": {customer}, "maxResults": {"1000"}}
	err := pages(ctx, bearer, licensingBase+"/product/"+workspaceProduct+"/users", query, func(body []byte) (string, error) {
		var page struct {
			Items []assignment `json:"items"`
			Next  string       `json:"nextPageToken"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return "", err
		}
		found = append(found, page.Items...)
		return page.Next, nil
	})

	return found, err
}

func (*Workspace) Integrations() []integrations.Integration {
	return []integrations.Integration{{
		Key:        "workspace",
		Name:       "Google Workspace",
		Summary:    "Read client Workspace accounts' users, licenses, and 2-Step Verification through one service account, read-only.",
		Icon:       "mail",
		Permission: ManagePermission,
		Guide: []string{
			"In Google Cloud, create a project, enable the Admin SDK API and the Enterprise License Manager API, and create a service account in it.",
			"On the service account, add a JSON key and paste the whole file here. Tradehall keeps it encrypted.",
			"Then, in each client's Admin console, allow the service account's client ID the scopes shown here under domain-wide delegation, and name an admin on the account's page in Tradehall.",
		},
		DocsURL: "https://hudsonville-digital-foundry.github.io/tradehall/docs/google-workspace/",
		Fields: []integrations.Field{
			{Key: "key", Label: "Service account key (JSON)", Kind: integrations.Secret, Placeholder: `{"type": "service_account", ...}`, Hint: "Paste the whole key file."},
		},
		Status:     accountStatus,
		Connect:    connectAccount,
		Test:       testAccount,
		Disconnect: disconnectAccount,
	}}
}

func accountStatus(ctx context.Context) (integrations.Status, error) {
	account, ok, err := savedAccount(ctx)
	if err != nil || !ok {
		return integrations.Status{}, err
	}

	return integrations.Status{
		Connected: true, Account: account.ClientEmail, Saved: map[string]bool{"key": true},
		Facts: []integrations.Fact{
			{Label: "Client ID for domain-wide delegation", Value: account.ClientID},
			{Label: "OAuth scopes", Value: scopeList()},
		},
	}, nil
}

func connectAccount(ctx context.Context, values integrations.Values) (string, error) {
	text := values.Get("key")
	if text == "" {
		return "", integrations.Refuse("key", "Paste the service account's JSON key.")
	}
	account, err := parseKey(text)
	if err != nil {
		return "", integrations.Refuse("key", strings.ToUpper(err.Error()[:1])+err.Error()[1:]+".")
	}
	if _, err := token(ctx, account, ""); err != nil {
		return "", integrations.Refuse("key", "Google didn't accept the key, so nothing was saved: "+err.Error())
	}
	sealed, err := crypt.EncryptString(ctx, account.PrivateKey)
	if err != nil {
		return "", err
	}
	account.PrivateKey = sealed
	if err := settings.Put(ctx, accountSetting, account); err != nil {
		return "", err
	}

	return fmt.Sprintf("The service account is connected. In each client's Admin console, allow client ID %s the scopes shown on this card.", account.ClientID), nil
}

func testAccount(ctx context.Context, _ string) (string, error) {
	account, ok, err := savedAccount(ctx)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNoAccount
	}
	if _, err := token(ctx, account, ""); err != nil {
		return "", err
	}

	return "Google accepted the service account's key.", nil
}

func disconnectAccount(ctx context.Context) (string, error) {
	if err := settings.Forget(ctx, accountSetting); err != nil {
		return "", err
	}

	return "The Google Workspace service account is disconnected, so syncs stop. Delete its key in Google Cloud if you won't use it again.", nil
}

// lastLogin reads Google's last sign-in time, which is the Unix epoch for someone who never has.
func lastLogin(value string) *time.Time {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil || at.Year() < 2000 {
		return nil
	}

	return &at
}
