package umami

import (
	"context"

	"go.laravel.com/model"

	"tradehall/core/tools"
	"tradehall/modules/websites"
)

func allTools() []tools.Tool {
	websiteID := map[string]any{"type": "integer", "description": "The Tradehall website's ID, from websites_list."}
	byWebsite := map[string]any{"type": "object", "properties": map[string]any{"website_id": websiteID}, "required": []string{"website_id"}}

	return []tools.Tool{
		{
			Name: "umami_list_sites", Module: "umami", Title: "List Umami sites",
			Description: "The sites in the connected Umami analytics install, with the Tradehall website each is linked to, if any. " +
				"Use it to find the Umami site to link a website to.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: websites.ViewPermission, Effect: tools.Read, Run: listSitesTool,
		},
		{
			Name: "umami_get_stats", Module: "umami", Title: "Get a website's traffic",
			Description: "Visitors, visits, page views, bounce rate, average visit length, and the top five pages by visitors " +
				"from Umami for a website linked to it, over the last `days` days (1 to 90, default 30), with the same totals for the days before.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"website_id": websiteID,
				"days":       map[string]any{"type": "integer", "minimum": 1, "maximum": 90},
			}, "required": []string{"website_id"}},
			Permission: websites.ViewPermission, Effect: tools.Read, Run: statsTool,
		},
		{
			Name: "umami_link", Module: "umami", Title: "Link a website to Umami",
			Description: "Link a Tradehall website to a site in Umami, replacing any earlier link, so its traffic shows on the website " +
				"page and in the client's portal. Leave out umami_website_id to pick the Umami site with the website's domain.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"website_id":       websiteID,
				"umami_website_id": map[string]any{"type": "string", "description": "The Umami site's ID, from umami_list_sites."},
			}, "required": []string{"website_id"}},
			Permission: websites.ManagePermission, Effect: tools.Write, Run: linkTool,
		},
		{
			Name: "umami_create_site", Module: "umami", Title: "Create an Umami site for a website",
			Description: "Add a site to Umami for a Tradehall website, named after the client and website, link it, and return the " +
				"tracking tag to put in the site's <head>. Use it when setting up a new client site.",
			Schema:     byWebsite,
			Permission: websites.ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "umami_unlink", Module: "umami", Title: "Unlink a website from Umami",
			Description: "Stop showing Umami traffic for a website. The site and its data stay in Umami.",
			Schema:      byWebsite,
			Permission:  websites.ManagePermission, Effect: tools.Write, Run: unlinkTool,
		},
	}
}

type websiteRequest struct {
	WebsiteID      int64  `json:"website_id"`
	Days           int    `json:"days"`
	UmamiWebsiteID string `json:"umami_website_id"`
}

func listSitesTool(ctx context.Context, call tools.Invocation) (any, error) {
	sites, err := listSites(ctx, current(ctx))
	if err != nil {
		return nil, err
	}
	links, err := model.Query[Site]().Get(ctx)
	if err != nil {
		return nil, err
	}
	linkedTo := map[string][]int64{}
	for _, link := range links {
		// Only websites the caller may see, so a role kept to some clients learns nothing of others.
		if _, err := toolWebsite(ctx, call.User, link.WebsiteID, websites.ViewPermission); err == nil {
			linkedTo[link.UmamiID] = append(linkedTo[link.UmamiID], link.WebsiteID)
		} else if tools.KindOf(err) != tools.KindNotFound {
			return nil, err
		}
	}
	rows := []map[string]any{}
	for _, site := range sites {
		rows = append(rows, map[string]any{"id": site.ID, "name": site.Name, "domain": site.Domain, "linked_website_ids": linkedTo[site.ID]})
	}

	return map[string]any{"sites": rows}, nil
}

func statsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	days := input.Days
	if days == 0 {
		days = panelDays
	}
	if days < 1 || days > 90 {
		return nil, tools.InvalidInput("days must be from 1 to 90")
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, websites.ViewPermission)
	if err != nil {
		return nil, err
	}
	site, err := linkedSite(ctx, website.ID)
	if err != nil {
		return nil, err
	}
	if site == nil {
		return nil, tools.InvalidInput("this website isn't linked to Umami; use umami_link or umami_create_site first")
	}
	r, err := report(ctx, *site, days)
	if err != nil {
		return nil, err
	}

	return map[string]any{"website_id": website.ID, "umami_site": site.Name, "dashboard_url": current(ctx).siteURL(site.UmamiID), "traffic": r}, nil
}

func linkResult(ctx context.Context, website websites.Website, site Site) map[string]any {
	c := current(ctx)

	return map[string]any{
		"website_id": website.ID, "umami_website_id": site.UmamiID, "umami_site": site.Name, "domain": site.Domain,
		"dashboard_url": c.siteURL(site.UmamiID), "tracking_tag": c.snippet(site.UmamiID),
	}
}

func linkTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, websites.ManagePermission)
	if err != nil {
		return nil, err
	}
	site, err := Link(ctx, website, input.UmamiWebsiteID)
	if err != nil {
		return nil, tools.InvalidInput(err.Error())
	}

	return linkResult(ctx, website, site), nil
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, websites.ManagePermission)
	if err != nil {
		return nil, err
	}
	site, err := Create(ctx, website)
	if err != nil {
		return nil, err
	}

	return linkResult(ctx, website, site), nil
}

func unlinkTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, websites.ManagePermission)
	if err != nil {
		return nil, err
	}
	if err := Unlink(ctx, website); err != nil {
		return nil, err
	}

	return map[string]any{"website_id": website.ID, "unlinked": true}, nil
}
