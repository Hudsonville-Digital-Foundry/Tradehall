package bugsink

import (
	"context"
	"slices"

	"go.laravel.com/model"

	"tradehall/core/tools"
	"tradehall/modules/websites"
)

func allTools() []tools.Tool {
	websiteID := map[string]any{"type": "integer", "description": "The Tradehall website's ID, from websites_list."}
	byWebsite := map[string]any{"type": "object", "properties": map[string]any{"website_id": websiteID}, "required": []string{"website_id"}}

	return []tools.Tool{
		{
			Name: "bugsink_list_projects", Module: "bugsink", Title: "List Bugsink projects",
			Description: "The projects in the connected Bugsink error tracker, with the Tradehall website each is linked to, if any. " +
				"Use it to find the project to link a website to.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: websites.ViewPermission, Effect: tools.Read, Run: listProjectsTool,
		},
		{
			Name: "bugsink_list_issues", Module: "bugsink", Title: "List a website's errors",
			Description: "Issues (grouped errors) from Bugsink for a website linked to it, most recently seen first, with event counts, " +
				"when each was first and last seen, and a link to it in Bugsink. state is open (default: neither resolved nor muted), " +
				"unresolved, resolved, muted, or all. Also returns the events over the last 24 hours.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"website_id": websiteID,
				"state":      map[string]any{"type": "string", "enum": states},
				"limit":      map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
			}, "required": []string{"website_id"}},
			Permission: websites.ViewPermission, Effect: tools.Read, Run: listIssuesTool,
		},
		{
			Name: "bugsink_link", Module: "bugsink", Title: "Link a website to Bugsink",
			Description: "Link a Tradehall website to a Bugsink project, replacing any earlier link, so its open errors show on the " +
				"website page. Leave out project_id to pick the project named for the website's domain or name.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"website_id": websiteID,
				"project_id": map[string]any{"type": "integer", "description": "The Bugsink project's number, from bugsink_list_projects."},
			}, "required": []string{"website_id"}},
			Permission: websites.ManagePermission, Effect: tools.Write, Run: linkTool,
		},
		{
			Name: "bugsink_create_project", Module: "bugsink", Title: "Create a Bugsink project for a website",
			Description: "Add a project to Bugsink for a Tradehall website, named for its domain, link it, and return the DSN to give the " +
				"site's Sentry SDK. Use it when setting up a new client site. team_id picks the Bugsink team; leave it out for the only " +
				"team, or the first by name.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"website_id": websiteID,
				"team_id":    map[string]any{"type": "string", "description": "A Bugsink team's ID."},
			}, "required": []string{"website_id"}},
			Permission: websites.ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "bugsink_unlink", Module: "bugsink", Title: "Unlink a website from Bugsink",
			Description: "Stop showing Bugsink errors for a website. The project and its errors stay in Bugsink.",
			Schema:      byWebsite,
			Permission:  websites.ManagePermission, Effect: tools.Write, Run: unlinkTool,
		},
	}
}

var states = []string{"open", "unresolved", "resolved", "muted", "all"}

type websiteRequest struct {
	WebsiteID int64  `json:"website_id"`
	ProjectID int64  `json:"project_id"`
	TeamID    string `json:"team_id"`
	State     string `json:"state"`
	Limit     int    `json:"limit"`
}

func listProjectsTool(ctx context.Context, call tools.Invocation) (any, error) {
	projects, err := listProjects(ctx, current(ctx))
	if err != nil {
		return nil, err
	}
	links, err := model.Query[Project]().Get(ctx)
	if err != nil {
		return nil, err
	}
	linkedTo := map[int64][]int64{}
	for _, link := range links {
		// Only websites the caller may see, so a role kept to some clients learns nothing of others.
		if _, err := toolWebsite(ctx, call.User, link.WebsiteID, websites.ViewPermission); err == nil {
			linkedTo[link.ProjectID] = append(linkedTo[link.ProjectID], link.WebsiteID)
		} else if tools.KindOf(err) != tools.KindNotFound {
			return nil, err
		}
	}
	rows := []map[string]any{}
	for _, project := range projects {
		rows = append(rows, map[string]any{"id": project.ID, "name": project.Name, "slug": project.Slug, "linked_website_ids": linkedTo[project.ID]})
	}

	return map[string]any{"projects": rows}, nil
}

func listIssuesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[websiteRequest](call)
	if err != nil {
		return nil, err
	}
	state := input.State
	if state == "" {
		state = "open"
	}
	if !slices.Contains(states, state) {
		return nil, tools.InvalidInput("state must be one of open, unresolved, resolved, muted, or all")
	}
	limit := input.Limit
	if limit == 0 {
		limit = 25
	}
	if limit < 1 || limit > 100 {
		return nil, tools.InvalidInput("limit must be from 1 to 100")
	}
	website, err := toolWebsite(ctx, call.User, input.WebsiteID, websites.ViewPermission)
	if err != nil {
		return nil, err
	}
	project, err := linkedProject(ctx, website.ID)
	if err != nil {
		return nil, err
	}
	if project == nil {
		return nil, tools.InvalidInput("this website isn't linked to Bugsink; use bugsink_link or bugsink_create_project first")
	}
	c := current(ctx)
	found, more, err := issues(ctx, c, project.ProjectID, state, limit)
	if err != nil {
		return nil, err
	}
	events, err := eventsLastDay(ctx, c, project.ProjectID)
	if err != nil {
		return nil, err
	}
	rows := []Issue{}
	for _, i := range found {
		rows = append(rows, issueOf(c, i))
	}

	return map[string]any{
		"website_id": website.ID, "bugsink_project": project.Name, "dashboard_url": c.projectURL(project.ProjectID),
		"state": state, "issues": rows, "more": more, "events_last_24h": events,
	}, nil
}

func linkResult(ctx context.Context, website websites.Website, project Project) (map[string]any, error) {
	c := current(ctx)
	remote, err := getProject(ctx, c, project.ProjectID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"website_id": website.ID, "project_id": project.ProjectID, "bugsink_project": project.Name,
		"dashboard_url": c.projectURL(project.ProjectID), "dsn": c.dsn(remote.DSN),
	}, nil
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
	project, err := Link(ctx, website, input.ProjectID)
	if err != nil {
		return nil, tools.InvalidInput(err.Error())
	}

	return linkResult(ctx, website, project)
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
	project, err := Create(ctx, website, input.TeamID)
	if err != nil {
		return nil, err
	}

	return linkResult(ctx, website, project)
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
