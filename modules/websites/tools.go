package websites

import (
	"context"

	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	text := map[string]any{"type": "string"}
	details := map[string]any{
		"client_id":      id,
		"name":           map[string]any{"type": "string", "description": "What staff call the site, such as \"Craft Coffee shop\"."},
		"url":            map[string]any{"type": "string", "description": "The address to check, such as https://example.com."},
		"host":           map[string]any{"type": "string", "description": "Where it's hosted, such as Cloudflare Pages or WP Engine."},
		"stack":          map[string]any{"type": "string", "description": "What it's built with, such as WordPress or Astro."},
		"repository_url": text,
		"admin_url":      text,
		"expected_text":  map[string]any{"type": "string", "description": "Text the page must contain to count as up. Leave out to accept any page that answers 2xx or 3xx."},
		"notes":          map[string]any{"type": "string", "description": "Staff-only notes. Never put passwords here."},
		"monitored":      map[string]any{"type": "boolean", "description": "Check it every five minutes and alert staff. Defaults to true."},
		"portal_visible": map[string]any{"type": "boolean", "description": "Show it and its uptime in the client's portal. Defaults to true."},
	}

	return []tools.Tool{
		{
			Name: "websites_list", Module: "websites", Title: "List websites",
			Description: "Client websites with their status (up, down, unknown, or paused), uptime over the last 30 days, " +
				"and days until their TLS certificate expires. Pass client_id for one client's, or status to filter.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id, "status": map[string]any{"type": "string", "enum": []string{"up", "down", "unknown", "paused"}},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "websites_get", Module: "websites", Title: "Get a website",
			Description: "One website's hosting details, last check, certificate, notes, recent outages, and the panels " +
				"other modules add, such as traffic from Cloudflare.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"website_id": id}, "required": []string{"website_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "websites_create", Module: "websites", Title: "Add a website",
			Description: "Record a client's website. It's checked every five minutes unless monitored is false, and shows in " +
				"the client's portal unless portal_visible is false, so confirm with the user before showing it to the client.",
			Schema:     map[string]any{"type": "object", "properties": details, "required": []string{"client_id", "name", "url"}},
			Permission: ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "websites_update", Module: "websites", Title: "Change a website",
			Description: "Change a website's details, turn its checks on or off, show or hide it in the client's portal, or " +
				"move it to another client. Send only the fields to change. Showing it in the portal makes it visible to " +
				"the client, so confirm that with the user first.",
			Schema:     map[string]any{"type": "object", "properties": withID(details), "required": []string{"website_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "websites_check", Module: "websites", Title: "Check a website now",
			Description: "Request a monitored website and read its TLS certificate now, and save what was found. A website counts " +
				"as down after two failed checks in a row, which emails staff.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"website_id": id}, "required": []string{"website_id"}},
			Permission: ManagePermission, Effect: tools.Write, Run: checkTool,
		},
	}
}

func withID(properties map[string]any) map[string]any {
	with := map[string]any{"website_id": map[string]any{"type": "integer"}}
	for key, value := range properties {
		with[key] = value
	}

	return with
}

type listRequest struct {
	ClientID *int64  `json:"client_id"`
	Status   *string `json:"status"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listRequest](call)
	if err != nil {
		return nil, err
	}
	visible, err := visibleWebsites(ctx, call.User, ViewPermission)
	if err != nil {
		return nil, err
	}
	query := model.Query[Website]().Scope(visible).With("client").OrderBy("name")
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := summaries(ctx, found)

	return map[string]any{"websites": rows}, err
}

type websiteRequest struct {
	WebsiteID int64 `json:"website_id"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, ViewPermission)
	if err != nil {
		return nil, err
	}

	result, err := detail(ctx, website)
	if err != nil {
		return nil, err
	}
	result["panels"] = panelsFor(ctx, call.User, website, false)

	return result, nil
}

func detail(ctx context.Context, website Website) (map[string]any, error) {
	row, err := summary(ctx, website)
	if err != nil {
		return nil, err
	}
	outages, err := model.Query[Outage]().WhereEq("website_id", website.ID).OrderByDesc("started_at").Limit(10).Get(ctx)
	if err != nil {
		return nil, err
	}
	row["repository_url"], row["admin_url"], row["expected_text"], row["notes"] = website.RepositoryURL, website.AdminURL, website.ExpectedText, website.Notes
	row["outages"] = outages

	return map[string]any{"website": row}, nil
}

type detailsRequest struct {
	WebsiteID     int64   `json:"website_id"`
	ClientID      *int64  `json:"client_id"`
	Name          *string `json:"name"`
	URL           *string `json:"url"`
	Host          *string `json:"host"`
	Stack         *string `json:"stack"`
	RepositoryURL *string `json:"repository_url"`
	AdminURL      *string `json:"admin_url"`
	ExpectedText  *string `json:"expected_text"`
	Notes         *string `json:"notes"`
	Monitored     *bool   `json:"monitored"`
	PortalVisible *bool   `json:"portal_visible"`
}

// apply lays the fields the model sent over the website's current details.
func (in detailsRequest) apply(details Details) Details {
	if in.Name != nil {
		details.Name = *in.Name
	}
	if in.URL != nil {
		details.URL = *in.URL
	}
	for _, field := range []struct{ from, to **string }{
		{&in.Host, &details.Host}, {&in.Stack, &details.Stack}, {&in.RepositoryURL, &details.RepositoryURL},
		{&in.AdminURL, &details.AdminURL}, {&in.ExpectedText, &details.ExpectedText}, {&in.Notes, &details.Notes},
	} {
		if *field.from != nil {
			*field.to = *field.from
		}
	}
	if in.Monitored != nil {
		details.Monitored = *in.Monitored
	}
	if in.PortalVisible != nil {
		details.PortalVisible = *in.PortalVisible
	}

	return details
}

func (in detailsRequest) check(details Details) error {
	switch {
	case len(details.Name) == 0 || len(details.Name) > 255:
		return tools.InvalidInput("name is required, 255 characters at most.")
	case len(details.URL) > 2048 || !validURL(details.URL):
		return tools.InvalidInput("url must be an http or https address, such as https://example.com.")
	}

	return nil
}

func detailsOf(website Website) Details {
	return Details{
		Name: website.Name, URL: website.URL, Host: website.Host, Stack: website.Stack, RepositoryURL: website.RepositoryURL,
		AdminURL: website.AdminURL, ExpectedText: website.ExpectedText, Notes: website.Notes,
		Monitored: website.Monitored, PortalVisible: website.PortalVisible,
	}
}

func clientFor(ctx context.Context, user *models.User, clientID int64) error {
	if _, err := model.Find[models.Client](ctx, clientID); err != nil {
		return tools.NotFound("client")
	}
	if user == nil {
		return nil
	}
	if allowed, err := access.MayUseForClient(ctx, user, ManagePermission, clientID); err != nil {
		return err
	} else if !allowed {
		return tools.NotFound("client")
	}

	return nil
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[detailsRequest](call)
	if err != nil {
		return nil, err
	}
	if input.ClientID == nil {
		return nil, tools.InvalidInput("client_id is required.")
	}
	details := input.apply(Details{Monitored: true, PortalVisible: true})
	if err := input.check(details); err != nil {
		return nil, err
	}
	if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
		return nil, err
	}
	website, err := Add(ctx, *input.ClientID, details, call.User)
	if err != nil {
		return nil, err
	}

	return detail(ctx, website)
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[detailsRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, ManagePermission)
	if err != nil {
		return nil, err
	}
	details := input.apply(detailsOf(website))
	if err := input.check(details); err != nil {
		return nil, err
	}
	if input.ClientID != nil && *input.ClientID != website.ClientID {
		if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
			return nil, err
		}
		if err := moveTo(ctx, &website, *input.ClientID); err != nil {
			return nil, err
		}
	}
	website, err = Change(ctx, website, details)
	if err != nil {
		return nil, err
	}

	return detail(ctx, website)
}

func checkTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, ManagePermission)
	if err != nil {
		return nil, err
	}
	if !website.Monitored {
		return nil, tools.InvalidInput("Checks are off for this website. Turn them on with websites_update first.")
	}
	website, err = Check(ctx, website)
	if err != nil {
		return nil, err
	}

	return detail(ctx, website)
}
