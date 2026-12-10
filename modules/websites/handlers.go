package websites

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
}

type WebsiteForm struct {
	ClientID      int64   `json:"client_id"`
	Name          string  `json:"name"`
	URL           string  `json:"url"`
	Host          *string `json:"host"`
	Stack         *string `json:"stack"`
	RepositoryURL *string `json:"repository_url"`
	AdminURL      *string `json:"admin_url"`
	ExpectedText  *string `json:"expected_text"`
	Notes         *string `json:"notes"`
	Monitored     bool    `json:"monitored"`
	PortalVisible bool    `json:"portal_visible"`
}

func (f *WebsiteForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.URL, rule.Required, rule.Max(2048)),
		rule.Field(&f.Host, rule.Max(255)),
		rule.Field(&f.Stack, rule.Max(255)),
		rule.Field(&f.RepositoryURL, rule.Max(2048)),
		rule.Field(&f.AdminURL, rule.Max(2048)),
		rule.Field(&f.ExpectedText, rule.Max(255)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f WebsiteForm) details() Details {
	return Details{
		Name: f.Name, URL: f.URL, Host: f.Host, Stack: f.Stack, RepositoryURL: f.RepositoryURL, AdminURL: f.AdminURL,
		ExpectedText: f.ExpectedText, Notes: f.Notes, Monitored: f.Monitored, PortalVisible: f.PortalVisible,
	}
}

// summary is a website with its uptime over the last 30 days and its certificate's days left.
func summary(ctx context.Context, website Website) (map[string]any, error) {
	now := date.Now(ctx)
	since := now.AddDate(0, 0, -30)
	outages, err := model.Query[Outage]().WhereEq("website_id", website.ID).
		Where("started_at", "<", now).WhereGroup(func(q *model.Builder[Outage]) *model.Builder[Outage] {
		return q.WhereNull("ended_at").OrWhere("ended_at", ">", since)
	}).Get(ctx)
	if err != nil {
		return nil, err
	}
	row := map[string]any{
		"id": website.ID, "client_id": website.ClientID, "client": website.Client, "name": website.Name, "url": website.URL,
		"host": website.Host, "stack": website.Stack, "monitored": website.Monitored, "portal_visible": website.PortalVisible,
		"status": website.Status, "last_checked_at": website.LastCheckedAt, "last_status_code": website.LastStatusCode,
		"last_response_ms": website.LastResponseMs, "last_error": website.LastError, "down_since": website.DownSince,
		"cert_expires_at": website.CertExpiresAt, "cert_issuer": website.CertIssuer, "cert_error": website.CertError,
		"uptime_30d": nil, "cert_days_left": nil,
	}
	if uptime, ok := Uptime(website, outages, since, now); ok && website.LastCheckedAt != nil {
		row["uptime_30d"] = uptime
	}
	if left, ok := website.CertDaysLeft(now); ok {
		row["cert_days_left"] = left
	}

	return row, nil
}

func summaries(ctx context.Context, found []Website) ([]map[string]any, error) {
	rows := make([]map[string]any, len(found))
	for i, website := range found {
		row, err := summary(ctx, website)
		if err != nil {
			return nil, err
		}
		rows[i] = row
	}

	return rows, nil
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleWebsites(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Website](r, clients, "websites.client_id")
	if err != nil {
		return web.Fail(err)
	}
	status := lists.Is[Website]("status", "Status", "websites.status",
		lists.Option{Value: "", Label: "All"}, lists.Option{Value: string(Down), Label: "Down"}, lists.Option{Value: string(Up), Label: "Up"},
		lists.Option{Value: string(Unknown), Label: "Not checked"}, lists.Option{Value: string(Paused), Label: "Checks off"})
	status.Tabs = true
	shown, list, err := lists.Get(r, model.Query[Website]().Scope(visible).With("client"), lists.Spec[Website]{
		SearchPlaceholder: "Find a site, address, or client",
		Search: func(q *model.Builder[Website], pattern string) *model.Builder[Website] {
			q = q.WhereLike("websites.name", pattern, false).OrWhereLike("websites.url", pattern, false).OrWhereLike("websites.host", pattern, false)

			return lists.OrClientNamed(q, "websites.client_id", pattern)
		},
		Sorts: map[string]string{
			"cert": "websites.cert_expires_at",
			"name": "lower(websites.name)", "client": lists.ClientName("websites.client_id"),
			"status":  "case websites.status when 'down' then 0 when 'unknown' then 1 when 'up' then 2 else 3 end",
			"checked": "websites.last_checked_at",
		},
		Sort: "name", Tiebreak: "websites.id",
		Filters: []lists.Filter[Website]{status, client},
	})
	if err != nil {
		return web.Fail(err)
	}
	rows, err := summaries(r, shown)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Websites/Index", inertia.Props{"websites": rows, "list": list, "can_manage": canManage})
}

func formProps(r *web.Request) (inertia.Props, error) {
	choices, err := access.ScopeClients(r, models.CurrentUser(r), ManagePermission)
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(clients))
	for i, client := range clients {
		options[i] = map[string]any{"id": client.ID, "name": client.Name}
	}

	return inertia.Props{"clients": options}, nil
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["website"], props["client_id"] = nil, query.Client

	return inertia.Render("Websites/Form", props)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[WebsiteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !validURL(input.URL) {
		return web.Invalid("url", "Enter the site's address, such as https://example.com.")
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	website, err := Add(r, input.ClientID, input.details(), user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Website added.")

	return web.Redirect(websitePath(website))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	website, err := staffWebsite(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	row, err := summary(r, website)
	if err != nil {
		return web.Fail(err)
	}
	outages, err := model.Query[Outage]().WhereEq("website_id", website.ID).OrderByDesc("started_at").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, websiteRecord(website))
	if err != nil {
		return web.Fail(err)
	}
	row["repository_url"], row["admin_url"], row["expected_text"] = website.RepositoryURL, website.AdminURL, website.ExpectedText
	row["notes"], row["notes_html"] = website.Notes, markdown.NoteOf(website.Notes)
	panel, err := fields.PanelFor(r, user, "website", website.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Websites/Show", inertia.Props{
		"website": row, "outages": outages, "can_manage": canManage, "custom_fields": panel,
		"panels": panelsFor(r, user, website, false),
	})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	website, err := staffWebsite(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	props["website"], props["client_id"] = website, website.ClientID

	return inertia.Render("Websites/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	website, err := staffWebsite(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[WebsiteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !validURL(input.URL) {
		return web.Invalid("url", "Enter the site's address, such as https://example.com.")
	}
	if input.ClientID != website.ClientID {
		if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
			return web.Fail(err)
		} else if !allowed {
			return web.Invalid("client_id", "Pick a client you look after.")
		}
		if err := moveTo(r, &website, input.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	if _, err := Change(r, website, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Website saved.")

	return web.Redirect(websitePath(website))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	website, err := staffWebsite(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, website); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Website removed.")

	return web.Redirect("/websites")
}

// storeCheck handles POST /websites/{website}/checks: check the website now.
func storeCheck(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	website, err := staffWebsite(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if !website.Monitored {
		return web.Back().WithError("check", "Checks are off for this website. Turn them on to check it.")
	}
	checked, err := Check(r, website)
	if err != nil {
		return web.Fail(err)
	}
	message := "It's up."
	if checked.LastError != nil {
		message = *checked.LastError
	}
	inertia.Flash(r, "toast", "Checked. "+message)

	return web.Back()
}

func clientTab(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, ViewPermission, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleWebsites(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Website]().Scope(visible).WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := summaries(r, found)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Websites/ClientTab", inertia.Props{"client": client, "websites": rows, "can_manage": canManage})
}

// portalIndex handles GET /portal/websites: the contact's websites, whether each is up, its
// uptime this month, and when its certificate renews. Staff notes and links stay out.
func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalWebsites); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleWebsites(r, user, portalWebsites)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Website]().Scope(visible).WhereEq("portal_visible", true).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(found))
	for i, website := range found {
		row, err := summary(r, website)
		if err != nil {
			return web.Fail(err)
		}
		panel, err := fields.PortalPanelFor(r, "website", website.ID)
		if err != nil {
			return web.Fail(err)
		}
		rows[i] = map[string]any{
			"id": website.ID, "name": website.Name, "url": website.URL, "status": website.Status,
			"last_checked_at": website.LastCheckedAt, "down_since": website.DownSince, "uptime_30d": row["uptime_30d"],
			"cert_expires_at": website.CertExpiresAt, "custom_fields": panel,
			"panels": panelsFor(r, user, website, true),
		}
	}

	_, canAsk, err := access.PortalClient(r, user, portalChanges)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Websites/Portal", inertia.Props{"websites": rows, "can_ask_changes": canAsk})
}

// moveTo gives a website to another client.
func moveTo(ctx context.Context, website *Website, clientID int64) error {
	if err := model.Update(ctx, website, map[string]any{"client_id": clientID, "updated_at": time.Now()}); err != nil {
		return err
	}
	website.ClientID = clientID

	return nil
}
