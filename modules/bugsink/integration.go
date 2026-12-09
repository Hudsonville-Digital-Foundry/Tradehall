package bugsink

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"tradehall/core/access"
	"tradehall/core/integrations"
	stored "tradehall/core/settings"
)

func integration() integrations.Integration {
	return integrations.Integration{
		Key:        "bugsink",
		Name:       "Bugsink",
		Summary:    "Error tracking for the sites and apps you look after: open issues on each website's page, and the DSN to give a new site's Sentry SDK.",
		Icon:       "activity",
		Permission: access.Integrations,
		EnvVar:     "BUGSINK_TOKEN",
		Guide: []string{
			"In Bugsink 2.6 or later, open Tokens and create a global token for Tradehall with projects:read and issues:read. Add projects:manage and teams:read to create projects from Tradehall.",
			"Tradehall needs Bugsink's /api/canonical/0/ paths, so the address below must reach them from this server. The dashboard can stay private.",
			"Paste the address and token here. Tradehall lists your projects to check them before saving.",
		},
		DocsURL: "https://github.com/Hudsonville-Digital-Foundry/tradehall/blob/main/docs/analytics-and-errors.md",
		Fields: []integrations.Field{
			{Key: "url", Label: "Bugsink address", Kind: integrations.Text, Placeholder: "https://errors.example.com", Hint: "Where this server reaches Bugsink's API."},
			{Key: "token", Label: "API token", Kind: integrations.Secret, Hint: "A global token from Bugsink's Tokens page."},
			{Key: "dashboard_url", Label: "Dashboard address", Kind: integrations.Text, Optional: true, Placeholder: "https://bugsink.example.com", Hint: "Where staff open Bugsink, when it isn't the address above."},
			{Key: "ingest_url", Label: "Address in DSNs", Kind: integrations.Text, Optional: true, Placeholder: "https://errors.example.com", Hint: "The public address sites send errors to, when Bugsink's own DSNs show a private one."},
		},
		Status:     status,
		Connect:    connect,
		Test:       test,
		Disconnect: disconnect,
	}
}

func status(ctx context.Context) (integrations.Status, error) {
	if env := servicesOf(ctx).env; env.Token != "" {
		return integrations.Status{Connected: true, FromEnv: true, Account: "BUGSINK_TOKEN (" + env.URL + ")", Facts: facts(env)}, nil
	}
	saved, err := savedConnection(ctx)
	if err != nil {
		return integrations.Status{}, err
	}
	result := integrations.Status{
		Connected: saved.ready(),
		Values:    integrations.Values{"url": saved.URL, "dashboard_url": saved.DashboardURL, "ingest_url": saved.IngestURL},
		Saved:     map[string]bool{"token": saved.Token != ""},
	}
	if result.Connected {
		result.Account = saved.URL + " (token " + integrations.Hint(saved.Token) + ")"
		result.Facts = facts(saved)
	}

	return result, nil
}

func facts(c connection) []integrations.Fact {
	ingest := c.IngestURL
	if ingest == "" {
		ingest = "As Bugsink shows them"
	}

	return []integrations.Fact{{Label: "Dashboard", Value: c.dashboard()}, {Label: "DSNs", Value: ingest}}
}

func connect(ctx context.Context, values integrations.Values) (string, error) {
	if servicesOf(ctx).env.Token != "" {
		return "", integrations.ErrFromEnv
	}
	c := connection{
		URL:          trimURL(values.Get("url")),
		Token:        values.Get("token"),
		DashboardURL: trimURL(values.Get("dashboard_url")),
		IngestURL:    trimURL(values.Get("ingest_url")),
	}
	if c.Token == "" {
		// Changing only the addresses keeps the saved token.
		saved, err := savedConnection(ctx)
		if err != nil {
			return "", err
		}
		c.Token = saved.Token
	}
	if !webAddress(c.URL) {
		return "", integrations.Refuse("url", "Enter Bugsink's address, starting with https://.")
	}
	for field, address := range map[string]string{"dashboard_url": c.DashboardURL, "ingest_url": c.IngestURL} {
		if address != "" && !webAddress(address) {
			return "", integrations.Refuse(field, "Enter a full address, starting with https://, or leave it empty.")
		}
	}
	if c.Token == "" {
		return "", integrations.Refuse("token", "Paste a Bugsink API token.")
	}
	projects, err := listProjects(ctx, c)
	if errors.Is(err, errUnauthorized) {
		return "", integrations.Refuse("token", "Bugsink didn't accept the token, so nothing was saved. Use a global token with projects:read and issues:read.")
	}
	if err != nil {
		return "", integrations.Refuse("url", "Couldn't list Bugsink projects at that address, so nothing was saved: "+err.Error())
	}
	if err := saveConnection(ctx, c); err != nil {
		return "", err
	}

	return fmt.Sprintf("Bugsink is connected and has %s. Link websites to them from each website's page.", plural(len(projects), "project")), nil
}

func test(ctx context.Context, _ string) (string, error) {
	projects, err := listProjects(ctx, current(ctx))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Bugsink answered with %s.", plural(len(projects), "project")), nil
}

func disconnect(ctx context.Context) (string, error) {
	if servicesOf(ctx).env.Token != "" {
		return "", integrations.ErrFromEnv
	}
	if err := stored.Forget(ctx, connectionKey); err != nil {
		return "", err
	}

	return "Bugsink is disconnected. Websites keep their links, and their errors show again when you reconnect. Revoke the token in Bugsink if you won't use it.", nil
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
