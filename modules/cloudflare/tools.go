package cloudflare

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/tools"
	"tradehall/modules/websites"
)

func (*Cloudflare) Tools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	days := map[string]any{"type": "integer", "minimum": 1, "maximum": 30}

	return []tools.Tool{
		{
			Name: "cloudflare_list_connections", Module: "cloudflare", Title: "List Cloudflare tokens",
			Description: "The connected Cloudflare API tokens: the accounts each reaches, what each may read, and the last " +
				"error. Tokens themselves are never shown.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: ManagePermission, Effect: tools.Read, Run: listConnectionsTool,
		},
		{
			Name: "cloudflare_get_traffic", Module: "cloudflare", Title: "Get a website's traffic",
			Description: "A website's daily traffic from Cloudflare (requests, visits, bandwidth, cached requests, 4xx and 5xx " +
				"errors) and, when the site uses Web Analytics, page views, visitors and 75th percentile Core Web Vitals (LCP " +
				"and INP in ms, CLS). Days run through yesterday, UTC; days defaults to 7. Read nightly, so call " +
				"cloudflare_sync_traffic first for a site that has none yet.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"website_id": id, "days": days}, "required": []string{"website_id"}},
			Permission: websites.ViewPermission, Effect: tools.Read, Run: getTrafficTool,
		},
		{
			Name: "cloudflare_sync_traffic", Module: "cloudflare", Title: "Read a website's traffic now",
			Description: "Find the Cloudflare zone that serves a website and read its last days of traffic now (days defaults " +
				"to 7, at most 30), instead of waiting for the nightly read.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"website_id": id, "days": days}, "required": []string{"website_id"}},
			Permission: websites.ManagePermission, Effect: tools.Write, Run: syncTrafficTool,
		},
	}
}

type trafficRequest struct {
	WebsiteID int64 `json:"website_id"`
	Days      int   `json:"days"`
}

func listConnectionsTool(ctx context.Context, _ tools.Invocation) (any, error) {
	connections, err := model.Query[Connection]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, len(connections))
	for i, connection := range connections {
		rows[i] = map[string]any{
			"id": connection.ID, "name": connection.Name, "token_hint": connection.TokenHint, "accounts": connection.Accounts.V,
			"abilities": connection.Abilities.V, "cant_read": Missing(connection), "checked_at": connection.CheckedAt,
			"synced_at": connection.SyncedAt, "last_error": connection.LastError,
		}
	}

	return map[string]any{"connections": rows}, nil
}

func getTrafficTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[trafficRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := websites.ForTool(ctx, call.User, input.WebsiteID, websites.ViewPermission)
	if err != nil {
		return nil, err
	}

	return traffic(ctx, website, input.Days)
}

func syncTrafficTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[trafficRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := websites.ForTool(ctx, call.User, input.WebsiteID, websites.ManagePermission)
	if err != nil {
		return nil, err
	}
	if input.Days == 0 {
		input.Days = 7
	}
	if _, err := SyncTraffic(ctx, website, input.Days); err != nil {
		return nil, err
	}

	return traffic(ctx, website, input.Days)
}

func traffic(ctx context.Context, website websites.Website, days int) (map[string]any, error) {
	if days == 0 {
		days = 7
	}
	days = max(1, min(days, 30))
	site, err := model.Query[Site]().WhereEq("website_id", website.ID).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	totals, err := Window(ctx, website.ID, days, 1)
	if err != nil {
		return nil, err
	}
	rows, err := model.Query[Day]().WhereEq("website_id", website.ID).
		Where("day", ">=", totals.From).Where("day", "<=", totals.To).OrderBy("day").Get(ctx)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"website_id": website.ID, "url": website.URL, "totals": totals, "visitors": totals.Visitors(), "days": rows}
	if site.ID != 0 {
		result["zone"], result["synced_at"], result["last_error"] = site.ZoneName, site.SyncedAt, site.LastError
	}

	return result, nil
}
