package m365

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/httpclient"

	"tradehall/core/integrations"
	"tradehall/core/settings"
)

const (
	appSetting = "m365.graph"
	loginBase  = "https://login.microsoftonline.com"
	graphBase  = "https://graph.microsoft.com/v1.0"
	// ConsentPath is where Microsoft sends an admin back after consenting. Register it as a web
	// redirect URI on the app.
	ConsentPath = "/m365/consent"
)

// GraphPermissions are the application permissions the app needs, each read-only.
var GraphPermissions = []struct{ Name, Use string }{
	{"LicenseAssignment.Read.All", "Licenses: seats bought and in use"},
	{"User.Read.All", "Users, whether each is enabled, and their licenses"},
	{"AuditLog.Read.All", "Whether each user has registered for MFA"},
}

// App is the multi-tenant Entra app Tradehall reads client tenants through.
type App struct {
	ClientID string `json:"client_id"`
	// HomeTenant is the tenant the app is registered in, used to check the secret.
	HomeTenant string `json:"home_tenant"`
	Secret     string `json:"client_secret"`
}

// savedApp is the connected app with its secret decrypted, or false when none is connected.
func savedApp(ctx context.Context) (App, bool, error) {
	app, ok, err := settings.Get[App](ctx, appSetting)
	if err != nil || !ok || app.ClientID == "" {
		return App{}, false, err
	}
	secret, err := crypt.DecryptString(ctx, app.Secret)
	if err != nil {
		return App{}, false, fmt.Errorf("the saved Microsoft 365 app secret no longer decrypts (was APP_KEY changed?): %w", err)
	}
	app.Secret = secret

	return app, true, nil
}

// ErrNoApp is returned when no Entra app is connected on Settings > Integrations.
var ErrNoApp = errors.New("connect the Microsoft 365 app on Settings > Integrations first")

// GraphError is what Microsoft refused, with the status it answered.
type GraphError struct {
	Status  int
	Code    string
	Message string
}

func (e *GraphError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("Microsoft answered %d (%s): %s", e.Status, e.Code, e.Message)
	}

	return fmt.Sprintf("Microsoft answered %d: %s", e.Status, e.Message)
}

// Forbidden says the app lacks a permission or consent, or the tenant lacks a license the call needs.
func (e *GraphError) Forbidden() bool {
	return e.Status == http.StatusForbidden || e.Status == http.StatusUnauthorized
}

type tokenAnswer struct {
	AccessToken      string `json:"access_token"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// token gets an app-only Graph token for a tenant, by its ID or a domain.
func token(ctx context.Context, app App, tenant string) (string, error) {
	response, err := httpclient.Timeout(20*time.Second).Form(url.Values{
		"grant_type": {"client_credentials"}, "client_id": {app.ClientID}, "client_secret": {app.Secret},
		"scope": {"https://graph.microsoft.com/.default"},
	}).Post(ctx, loginBase+"/"+url.PathEscape(tenant)+"/oauth2/v2.0/token")
	if err != nil {
		return "", fmt.Errorf("couldn't reach Microsoft: %w", err)
	}
	answer, err := response.JSON[tokenAnswer]()
	if err != nil || (!response.Successful() && answer.Error == "") {
		return "", &GraphError{Status: response.Status, Message: "Microsoft sent a sign-in answer Tradehall couldn't read."}
	}
	if !response.Successful() {
		return "", &GraphError{Status: response.Status, Code: answer.Error, Message: firstLine(answer.ErrorDescription)}
	}

	return answer.AccessToken, nil
}

// tokenTenant is the directory ID an access token was issued for, from its tid claim.
func tokenTenant(bearer string) string {
	parts := strings.Split(bearer, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		TID string `json:"tid"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}

	return claims.TID
}

type graphPage[T any] struct {
	Value    []T    `json:"value"`
	NextLink string `json:"@odata.nextLink"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// list reads every page of a Graph collection.
func list[T any](ctx context.Context, bearer, path string) ([]T, error) {
	found := []T{}
	next := graphBase + path
	for pages := 0; next != "" && pages < 50; pages++ {
		response, err := httpclient.Token(bearer).Timeout(30*time.Second).Get(ctx, next)
		if err != nil {
			return nil, fmt.Errorf("couldn't reach Microsoft Graph: %w", err)
		}
		page, err := response.JSON[graphPage[T]]()
		if !response.Successful() {
			refused := &GraphError{Status: response.Status, Message: "the request was refused"}
			if err == nil && page.Error != nil {
				refused.Code, refused.Message = page.Error.Code, firstLine(page.Error.Message)
			}
			return nil, refused
		}
		if err != nil {
			return nil, fmt.Errorf("Microsoft Graph sent a response Tradehall couldn't read: %w", err)
		}
		found = append(found, page.Value...)
		next = page.NextLink
	}

	return found, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	line, _, _ = strings.Cut(line, "\r")

	return line
}

// ConsentURL is the link an admin of the client's tenant opens to let the app read it.
func ConsentURL(ctx context.Context, app App, tenant Tenant, state string) string {
	directory := tenant.Domain
	if tenant.TenantID != nil {
		directory = *tenant.TenantID
	}
	query := url.Values{"client_id": {app.ClientID}, "redirect_uri": {redirectURI(ctx)}, "state": {state}}

	return loginBase + "/" + url.PathEscape(directory) + "/adminconsent?" + query.Encode()
}

func redirectURI(ctx context.Context) string {
	return strings.TrimRight(config.From(ctx).App.URL, "/") + ConsentPath
}

func (*M365) Integrations() []integrations.Integration {
	return []integrations.Integration{{
		Key:        "m365",
		Name:       "Microsoft 365",
		Summary:    "Read client tenants' licenses, users, and MFA through one multi-tenant Entra app, read-only.",
		Icon:       "cloud",
		Permission: ManagePermission,
		Guide: []string{
			"In your own Entra admin center, register an app for accounts in any organizational directory, with a Web redirect URI of your Tradehall address followed by " + ConsentPath + ".",
			"Under API permissions add the Microsoft Graph application permissions LicenseAssignment.Read.All, User.Read.All, and AuditLog.Read.All, then create a client secret.",
			"Paste the application (client) ID, your tenant's ID or domain, and the secret here. Then open each client tenant in Microsoft 365 and connect it.",
		},
		DocsURL: "https://hudsonville-digital-foundry.github.io/tradehall/docs/microsoft-365/",
		Fields: []integrations.Field{
			{Key: "client_id", Label: "Application (client) ID", Placeholder: "00000000-0000-0000-0000-000000000000"},
			{Key: "home_tenant", Label: "Your tenant ID or domain", Placeholder: "yourcompany.onmicrosoft.com", Hint: "Where the app is registered."},
			{Key: "client_secret", Label: "Client secret", Kind: integrations.Secret, Hint: "The secret's value, not its ID."},
		},
		Status:     appStatus,
		Connect:    connectApp,
		Test:       testApp,
		Disconnect: disconnectApp,
	}}
}

func appStatus(ctx context.Context) (integrations.Status, error) {
	app, ok, err := savedApp(ctx)
	if err != nil || !ok {
		return integrations.Status{}, err
	}

	return integrations.Status{
		Connected: true, Account: "App " + app.ClientID,
		Values: integrations.Values{"client_id": app.ClientID, "home_tenant": app.HomeTenant}, Saved: map[string]bool{"client_secret": true},
		Facts: []integrations.Fact{{Label: "Redirect URI", Value: redirectURI(ctx)}},
	}, nil
}

func connectApp(ctx context.Context, values integrations.Values) (string, error) {
	app := App{ClientID: strings.TrimSpace(values.Get("client_id")), HomeTenant: strings.TrimSpace(values.Get("home_tenant")), Secret: values.Get("client_secret")}
	saved, hasSaved, err := savedApp(ctx)
	if err != nil {
		return "", err
	}
	if app.Secret == "" && hasSaved {
		app.Secret = saved.Secret
	}
	switch {
	case app.ClientID == "":
		return "", integrations.Refuse("client_id", "Paste the app's application (client) ID.")
	case app.HomeTenant == "":
		return "", integrations.Refuse("home_tenant", "Enter the tenant the app is registered in.")
	case app.Secret == "":
		return "", integrations.Refuse("client_secret", "Paste a client secret.")
	}
	if _, err := token(ctx, app, app.HomeTenant); err != nil {
		return "", integrations.Refuse("client_secret", "Microsoft didn't accept the app, so nothing was saved: "+err.Error())
	}
	sealed, err := crypt.EncryptString(ctx, app.Secret)
	if err != nil {
		return "", err
	}
	app.Secret = sealed
	if err := settings.Put(ctx, appSetting, app); err != nil {
		return "", err
	}

	return "The Microsoft 365 app is connected. Connect each client tenant from its page.", nil
}

func testApp(ctx context.Context, _ string) (string, error) {
	app, ok, err := savedApp(ctx)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNoApp
	}
	if _, err := token(ctx, app, app.HomeTenant); err != nil {
		return "", err
	}

	return "Microsoft accepted the app's secret.", nil
}

func disconnectApp(ctx context.Context) (string, error) {
	if err := settings.Forget(ctx, appSetting); err != nil {
		return "", err
	}

	return "The Microsoft 365 app is disconnected, so syncs stop. Delete its secret in Entra if you won't use it again.", nil
}
