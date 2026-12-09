package bugsink

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/websites"
)

func record(website websites.Website) access.Record {
	return access.Record{"client_id": website.ClientID}
}

// staffWebsite loads the route's website for a staff member whose grants for the permission reach
// it, as not found otherwise.
func staffWebsite(r *web.Request, permission string) (websites.Website, error) {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, permission); err != nil {
		return websites.Website{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("website"), 10, 64)
	if err != nil {
		return websites.Website{}, &web.Error{Status: http.StatusNotFound}
	}
	website, err := websites.Find(r, id)
	if err != nil {
		return website, err
	}

	return website, access.AuthorizeRecord(r, user, permission, record(website))
}

// toolWebsite loads a website for a tool, as not found when the caller's grants don't reach it.
func toolWebsite(ctx context.Context, user *models.User, id int64, permission string) (websites.Website, error) {
	website, err := websites.Find(ctx, id)
	if db.IsNotFound(err) {
		return website, tools.NotFound("website")
	}
	if err != nil {
		return website, err
	}
	if allowed, err := access.Allows(ctx, user, permission, record(website)); err != nil {
		return website, err
	} else if !allowed {
		return website, tools.NotFound("website")
	}

	return website, nil
}

// bugsinkPath is the website's Bugsink page.
func bugsinkPath(website websites.Website) string {
	return fmt.Sprintf("/websites/%d/bugsink", website.ID)
}

// show handles GET /websites/{website}/bugsink: the website's Bugsink project, DSN, and choices.
func show(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	canManage, err := access.Allows(r, user, websites.ManagePermission, record(website))
	if err != nil {
		return web.Fail(err)
	}
	project, err := linkedProject(r, website.ID)
	if err != nil {
		return web.Fail(err)
	}
	c := current(r)
	props := inertia.Props{
		"website":    map[string]any{"id": website.ID, "name": website.Name, "url": website.URL, "client": website.Client},
		"connected":  c.ready(),
		"can_manage": canManage,
		"project":    nil,
		"projects":   []map[string]any{},
		"suggested":  nil,
		"error":      nil,
	}
	var problems []string
	if project != nil && c.ready() {
		linked := map[string]any{"project_id": project.ProjectID, "name": project.Name, "dashboard_url": c.projectURL(project.ProjectID), "dsn": nil}
		if remote, err := getProject(r, c, project.ProjectID); err == nil {
			linked["dsn"] = c.dsn(remote.DSN)
		} else {
			problems = append(problems, err.Error())
		}
		props["project"] = linked
	}
	if c.ready() && canManage {
		projects, err := listProjects(r, c)
		if err != nil {
			problems = append(problems, err.Error())
		}
		options := []map[string]any{}
		for _, remote := range projects {
			options = append(options, map[string]any{"id": remote.ID, "label": remote.Name})
		}
		props["projects"] = options
		if suggested, ok := match(projects, website); ok {
			props["suggested"] = suggested.ID
		}
	}
	if len(problems) > 0 {
		props["error"] = problems[0]
	}

	return inertia.Render("Bugsink/Project", props)
}

type linkForm struct {
	ProjectID int64 `json:"project_id"`
}

func (f *linkForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ProjectID, rule.Required, rule.Min(1)))
}

// update handles PUT /websites/{website}/bugsink: link the website to a Bugsink project.
func update(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[linkForm]()
	if err != nil {
		return web.Fail(err)
	}
	project, err := Link(r, website, form.ProjectID)
	if err != nil {
		return web.Invalid("project_id", err.Error())
	}
	inertia.Flash(r, "toast", "Linked to "+project.Name+" in Bugsink.")

	return web.Redirect(bugsinkPath(website))
}

// store handles POST /websites/{website}/bugsink: create a project in Bugsink and link it.
func store(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	project, err := Create(r, website, "")
	if err != nil {
		return web.Invalid("project_id", "Bugsink didn't create the project: "+err.Error())
	}
	inertia.Flash(r, "toast", "Created "+project.Name+" in Bugsink. Give the site its DSN.")

	return web.Redirect(bugsinkPath(website))
}

// destroy handles DELETE /websites/{website}/bugsink: forget the link. Bugsink keeps the project.
func destroy(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Unlink(r, website); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Unlinked from Bugsink. The project and its errors stay in Bugsink.")

	return web.Redirect(bugsinkPath(website))
}
