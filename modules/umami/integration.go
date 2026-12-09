package umami

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"go.laravel.com/cache"

	"tradehall/core/access"
	"tradehall/core/integrations"
	stored "tradehall/core/settings"
)

func integration() integrations.Integration {
	return integrations.Integration{
		Key:        "umami",
		Name:       "Umami",
		Summary:    "Web analytics for the sites you look after: visitors and top pages on each website's page and in the client's portal, and a tracking tag to copy for new sites.",
		Icon:       "chart-column",
		Permission: access.Integrations,
		EnvVar:     "UMAMI_API_KEY",
		Guide: []string{
			"Use Umami 3.5 or later, self-hosted. In Umami, create an API key for Tradehall in your account settings. Keys start with umami_.",
			"Tradehall needs Umami's /api/websites paths, so the address below must reach them from this server. The dashboard can stay private.",
			"Paste the address and key here. Tradehall lists your Umami sites to check them before saving.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/analytics-and-errors.md",
		Fields: []integrations.Field{
			{Key: "url", Label: "Umami address", Kind: integrations.Text, Placeholder: "https://stats.example.com", Hint: "Where this server reaches Umami's API."},
			{Key: "api_key", Label: "API key", Kind: integrations.Secret, Placeholder: "umami_…", Hint: "Starts with umami_."},
			{Key: "dashboard_url", Label: "Dashboard address", Kind: integrations.Text, Optional: true, Placeholder: "https://umami.example.com", Hint: "Where staff open Umami, when it isn't the address above."},
			{Key: "script_url", Label: "Tracking script", Kind: integrations.Text, Optional: true, Placeholder: "https://stats.example.com/script.js", Hint: "The script sites load. Leave empty for the address above plus /script.js."},
		},
		Status:     status,
		Connect:    connect,
		Test:       test,
		Disconnect: disconnect,
	}
}

func status(ctx context.Context) (integrations.Status, error) {
	if env := servicesOf(ctx).env; env.APIKey != "" {
		return integrations.Status{Connected: true, FromEnv: true, Account: "UMAMI_API_KEY (" + env.URL + ")", Facts: facts(env)}, nil
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	result := integrations.Status{
		Connected: saved.ready(),
		Values:    integrations.Values{"url": saved.URL, "dashboard_url": saved.DashboardURL, "script_url": saved.ScriptURL},
		Saved:     map[string]bool{"api_key": saved.APIKey != ""},
	}
	if result.Connected {
		result.Account = saved.URL + " (key " + integrations.Hint(saved.APIKey) + ")"
		result.Facts = facts(saved)
	}

	return result, nil
}

func facts(c connection) []integrations.Fact {
	return []integrations.Fact{
		{Label: "Dashboard", Value: c.dashboard()},
		{Label: "Tracking script", Value: c.script()},
	}
}

func connect(ctx context.Context, values integrations.Values) (string, error) {
	if servicesOf(ctx).env.APIKey != "" {
		return "", integrations.ErrFromEnv
	}
	c := connection{
		URL:          trimURL(values.Get("url")),
		APIKey:       values.Get("api_key"),
		DashboardURL: trimURL(values.Get("dashboard_url")),
		ScriptURL:    trimURL(values.Get("script_url")),
	}
	if c.APIKey == "" {
		// Changing only the addresses keeps the saved key.
		saved, err := savedConnection(ctx)
		if err != nil {
			return "", err
		}
		c.APIKey = saved.APIKey
	}
	if !webAddress(c.URL) {
		return "", integrations.Refuse("url", "Enter Umami's address, starting with https://.")
	}
	for field, address := range map[string]string{"dashboard_url": c.DashboardURL, "script_url": c.ScriptURL} {
		if address != "" && !webAddress(address) {
			return "", integrations.Refuse(field, "Enter a full address, starting with https://, or leave it empty.")
		}
	}
	if c.APIKey == "" {
		return "", integrations.Refuse("api_key", "Paste an Umami API key.")
	}
	sites, err := listSites(ctx, c)
	if errors.Is(err, errUnauthorized) {
		return "", integrations.Refuse("api_key", "Umami didn't accept the key, so nothing was saved.")
	}
	if err != nil {
		return "", integrations.Refuse("url", "Couldn't list Umami sites at that address, so nothing was saved: "+err.Error())
	}
	if err := saveConnection(ctx, c); err != nil {
		return "", err
	}

	return fmt.Sprintf("Umami is connected and has %s. Link websites to them from each website's page.", plural(len(sites), "site")), nil
}

func test(ctx context.Context, _ string) (string, error) {
	sites, err := listSites(ctx, current(ctx))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Umami answered with %s.", plural(len(sites), "site")), nil
}

func disconnect(ctx context.Context) (string, error) {
	if servicesOf(ctx).env.APIKey != "" {
		return "", integrations.ErrFromEnv
	}
	if err := stored.Forget(ctx, connectionKey); err != nil {
		return "", err
	}
	_ = cache.Forget(ctx, sitesCacheKey)

	return "Umami is disconnected. Websites keep their links, and their traffic shows again when you reconnect. Delete the API key in Umami if you won't use it.", nil
}

func webAddress(raw string) bool {
	parsed, err := url.Parse(raw)

	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}
