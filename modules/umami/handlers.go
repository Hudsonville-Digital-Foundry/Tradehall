package umami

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

// umamiPath is the website's Umami page.
func umamiPath(website websites.Website) string {
	return fmt.Sprintf("/websites/%d/umami", website.ID)
}

// show handles GET /websites/{website}/umami: the website's Umami link, tracking tag, and choices.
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
	site, err := linkedSite(r, website.ID)
	if err != nil {
		return web.Fail(err)
	}
	c := current(r)
	props := inertia.Props{
		"website":    map[string]any{"id": website.ID, "name": website.Name, "url": website.URL, "client": website.Client},
		"connected":  c.ready(),
		"can_manage": canManage,
		"site":       nil,
		"sites":      []map[string]string{},
		"suggested":  nil,
		"error":      nil,
	}
	if site != nil && c.ready() {
		props["site"] = map[string]any{
			"umami_id": site.UmamiID, "name": site.Name, "domain": site.Domain,
			"dashboard_url": c.siteURL(site.UmamiID), "snippet": c.snippet(site.UmamiID),
		}
	}
	if c.ready() && canManage {
		sites, err := cachedSites(r, c)
		if err != nil {
			props["error"] = err.Error()
		}
		options := []map[string]string{}
		for _, remote := range sites {
			options = append(options, map[string]string{"id": remote.ID, "label": remote.label()})
		}
		props["sites"] = options
		if suggested, ok := match(sites, website); ok {
			props["suggested"] = suggested.ID
		}
	}

	return inertia.Render("Umami/Site", props)
}

type linkForm struct {
	UmamiWebsiteID string `json:"umami_website_id"`
}

func (f *linkForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.UmamiWebsiteID, rule.Required, rule.Max(64)))
}

// update handles PUT /websites/{website}/umami: link the website to an Umami site.
func update(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[linkForm]()
	if err != nil {
		return web.Fail(err)
	}
	site, err := Link(r, website, form.UmamiWebsiteID)
	if err != nil {
		return web.Invalid("umami_website_id", err.Error())
	}
	inertia.Flash(r, "toast", "Linked to "+site.Name+" in Umami.")

	return web.Redirect(umamiPath(website))
}

// store handles POST /websites/{website}/umami: create a site in Umami for the website and link it.
func store(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	site, err := Create(r, website)
	if err != nil {
		return web.Invalid("umami_website_id", "Umami didn't create the site: "+err.Error())
	}
	inertia.Flash(r, "toast", "Created "+site.Name+" in Umami. Add the tracking tag to the site.")

	return web.Redirect(umamiPath(website))
}

// destroy handles DELETE /websites/{website}/umami: forget the link. Umami keeps the site.
func destroy(r *web.Request) *web.Response {
	website, err := staffWebsite(r, websites.ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Unlink(r, website); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Unlinked from Umami. The site and its data stay in Umami.")

	return web.Redirect(umamiPath(website))
}
