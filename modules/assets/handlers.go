package assets

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
	Site   *int64 `json:"site"`
}

type AssetForm struct {
	ClientID       int64      `json:"client_id"`
	SiteID         *int64     `json:"site_id"`
	Name           string     `json:"name"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	Manufacturer   *string    `json:"manufacturer"`
	Model          *string    `json:"model"`
	Serial         *string    `json:"serial"`
	AssignedTo     *string    `json:"assigned_to"`
	PurchasedOn    *date.Date `json:"purchased_on"`
	WarrantyEndsOn *date.Date `json:"warranty_ends_on"`
	IPAddress      *string    `json:"ip_address"`
	Notes          *string    `json:"notes"`
	PortalVisible  bool       `json:"portal_visible"`
}

func (f *AssetForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Kind, rule.Required, rule.In(kinds...)),
		rule.Field(&f.Status, rule.Required, rule.In(statuses...)),
		rule.Field(&f.Manufacturer, rule.Max(255)),
		rule.Field(&f.Model, rule.Max(255)),
		rule.Field(&f.Serial, rule.Max(255)),
		rule.Field(&f.AssignedTo, rule.Max(255)),
		rule.Field(&f.IPAddress, rule.Max(64)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f AssetForm) details() Details {
	return Details{
		SiteID: f.SiteID, Name: f.Name, Kind: Kind(f.Kind), Status: Status(f.Status), Manufacturer: f.Manufacturer,
		Model: f.Model, Serial: f.Serial, AssignedTo: f.AssignedTo, PurchasedOn: f.PurchasedOn,
		WarrantyEndsOn: f.WarrantyEndsOn, IPAddress: f.IPAddress, Notes: f.Notes, PortalVisible: f.PortalVisible,
	}
}

type SiteForm struct {
	ClientID int64   `json:"client_id"`
	Name     string  `json:"name"`
	Address  *string `json:"address"`
	Notes    *string `json:"notes"`
}

func (f *SiteForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Address, rule.Max(1000)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f SiteForm) details() SiteDetails {
	return SiteDetails{Name: f.Name, Address: f.Address, Notes: f.Notes}
}

type ImportForm struct {
	ClientID int64  `json:"client_id"`
	CSV      string `json:"csv"`
}

func (f *ImportForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.CSV, rule.Required, rule.Max(5_000_000)),
	)
}

// row is an asset as lists, tools, and pages show it. Staff also see its IP address.
func row(ctx context.Context, asset Asset, staff bool) map[string]any {
	out := map[string]any{
		"id": asset.ID, "name": asset.Name, "kind": asset.Kind, "status": asset.Status, "site_id": asset.SiteID, "site": nil,
		"manufacturer": asset.Manufacturer, "model": asset.Model, "serial": asset.Serial, "assigned_to": asset.AssignedTo,
		"purchased_on": asset.PurchasedOn, "warranty_ends_on": asset.WarrantyEndsOn, "warranty_days_left": nil,
	}
	if asset.Site != nil {
		out["site"] = asset.Site.Name
	}
	if asset.WarrantyEndsOn != nil {
		out["warranty_days_left"] = date.Today(ctx).DaysUntil(*asset.WarrantyEndsOn)
	}
	if staff {
		out["client_id"], out["client"], out["ip_address"], out["portal_visible"] = asset.ClientID, asset.Client, asset.IPAddress, asset.PortalVisible
	}

	return out
}

func rows(ctx context.Context, found []Asset, staff bool) []map[string]any {
	out := make([]map[string]any, len(found))
	for i, asset := range found {
		out[i] = row(ctx, asset, staff)
	}

	return out
}

func siteRow(site Site, count int) map[string]any {
	return map[string]any{
		"id": site.ID, "client_id": site.ClientID, "name": site.Name, "address": site.Address, "notes": site.Notes, "assets": count,
	}
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	visible, err := visibleAssets(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Asset](r, clients, "assets.client_id")
	if err != nil {
		return web.Fail(err)
	}
	today := date.Today(r)
	status := lists.Filter[Asset]{
		Key: "status", Label: "Status", Default: "current", Tabs: true,
		Options: []lists.Option{
			{Value: "current", Label: "In use and spare"}, {Value: string(Retired), Label: "Retired"}, {Value: "", Label: "All"},
		},
		Apply: func(q *model.Builder[Asset], value string) *model.Builder[Asset] {
			if value == "current" {
				return q.WhereNe("assets.status", string(Retired))
			}

			return q.WhereEq("assets.status", value)
		},
	}
	found, list, err := lists.Get(r, model.Query[Asset]().Scope(visible).With("client").With("site"), lists.Spec[Asset]{
		SearchPlaceholder: "Find by name, serial, person, or client",
		Search: func(q *model.Builder[Asset], pattern string) *model.Builder[Asset] {
			q = q.WhereLike("assets.name", pattern, false).OrWhereLike("assets.serial", pattern, false).
				OrWhereLike("assets.model", pattern, false).OrWhereLike("assets.assigned_to", pattern, false).
				OrWhereLike("assets.ip_address", pattern, false)

			return lists.OrClientNamed(q, "assets.client_id", pattern)
		},
		Sorts: map[string]string{
			"name": "lower(assets.name)", "kind": "assets.kind", "client": lists.ClientName("assets.client_id"),
			"assigned": "lower(assets.assigned_to)", "warranty": "assets.warranty_ends_on",
		},
		Sort: "name", Tiebreak: "assets.id",
		Filters: []lists.Filter[Asset]{
			status,
			lists.Is[Asset]("kind", "Kind", "assets.kind", lists.Options(kinds...)...),
			{
				Key: "warranty", Label: "Warranty",
				Options: []lists.Option{{Value: "ending", Label: fmt.Sprintf("Ends in %d days", lookAhead)}, {Value: "ended", Label: "Ended"}},
				Apply: func(q *model.Builder[Asset], value string) *model.Builder[Asset] {
					if value == "ended" {
						return q.WhereNotNull("assets.warranty_ends_on").WhereLt("assets.warranty_ends_on", today)
					}

					return q.WhereNotNull("assets.warranty_ends_on").WhereBetween("assets.warranty_ends_on", today, today.AddDays(lookAhead))
				},
			},
			client,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assets/Index", inertia.Props{"assets": rows(r, found, true), "list": list, "can_manage": canManage})
}

// formProps are the clients the user may add assets for, and their sites.
func formProps(r *web.Request) (inertia.Props, error) {
	user := models.CurrentUser(r)
	choices, err := access.ScopeClients(r, user, ManagePermission)
	if err != nil {
		return nil, err
	}
	clients, err := model.Query[models.Client]().Scope(choices).OrderBy("name").Get(r)
	if err != nil {
		return nil, err
	}
	options := make([]map[string]any, len(clients))
	ids := make([]any, len(clients))
	for i, client := range clients {
		options[i] = map[string]any{"id": client.ID, "name": client.Name}
		ids[i] = client.ID
	}
	sites := []Site{}
	if len(ids) > 0 {
		if sites, err = model.Query[Site]().WhereIn("client_id", ids).OrderBy("name").Get(r); err != nil {
			return nil, err
		}
	}
	siteOptions := make([]map[string]any, len(sites))
	for i, site := range sites {
		siteOptions[i] = map[string]any{"id": site.ID, "client_id": site.ClientID, "name": site.Name}
	}

	return inertia.Props{"clients": options, "sites": siteOptions}, nil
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
	props["asset"], props["client_id"], props["site_id"] = nil, query.Client, query.Site

	return inertia.Render("Assets/Form", props)
}

// failSite turns a site from another client into a form error.
func failSite(err error) *web.Response {
	if errors.Is(err, ErrOtherClientsSite) {
		return web.Invalid("site_id", "Pick one of this client's sites.")
	}

	return web.Fail(err)
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AssetForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	asset, err := Add(r, input.ClientID, input.details(), user)
	if err != nil {
		return failSite(err)
	}
	inertia.Flash(r, "toast", "Asset added.")

	return web.Redirect(assetPath(asset))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ViewPermission); err != nil {
		return web.Fail(err)
	}
	asset, err := staffAsset(r, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, ManagePermission, clientRecord(asset.ClientID))
	if err != nil {
		return web.Fail(err)
	}
	out := row(r, asset, true)
	out["notes"], out["notes_html"] = asset.Notes, markdown.NoteOf(asset.Notes)
	if asset.Site != nil {
		out["site_address"] = asset.Site.Address
	}

	return inertia.Render("Assets/Show", inertia.Props{"asset": out, "can_manage": canManage})
}

func edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	asset, err := staffAsset(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	props, err := formProps(r)
	if err != nil {
		return web.Fail(err)
	}
	asset.Client, asset.Site = nil, nil
	props["asset"], props["client_id"], props["site_id"] = asset, asset.ClientID, asset.SiteID

	return inertia.Render("Assets/Form", props)
}

func update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	asset, err := staffAsset(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[AssetForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ClientID != asset.ClientID {
		if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
			return web.Fail(err)
		} else if !allowed {
			return web.Invalid("client_id", "Pick a client you look after.")
		}
		if asset, err = MoveTo(r, asset, input.ClientID); err != nil {
			return web.Fail(err)
		}
	}
	if _, err := Change(r, asset, input.details()); err != nil {
		return failSite(err)
	}
	inertia.Flash(r, "toast", "Asset saved.")

	return web.Redirect(assetPath(asset))
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	asset, err := staffAsset(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, asset); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Asset removed.")

	return web.Redirect(clientPath(asset.ClientID))
}

func storeSite(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[SiteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	if _, err := AddSite(r, input.ClientID, input.details(), user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Site added.")

	return web.Back()
}

func updateSite(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	site, err := staffSite(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[SiteForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := ChangeSite(r, site, input.details()); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Site saved.")

	return web.Back()
}

func destroySite(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	site, err := staffSite(r, ManagePermission)
	if err != nil {
		return web.Fail(err)
	}
	if err := RemoveSite(r, site); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Site removed. Its assets stay, without a site.")

	return web.Back()
}

func createImport(r *web.Request) *web.Response {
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
	props["client_id"], props["max_rows"] = query.Client, MaxImportRows

	return inertia.Render("Assets/Import", props)
}

func storeImport(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ImportForm]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayWriteFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	result, err := Import(r, input.ClientID, input.CSV, user)
	if err != nil {
		return web.Fail(err)
	}
	if len(result.Errors) > 0 {
		return web.Invalid("csv", importProblems(result.Errors))
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Imported: %d added, %d updated, %d new sites.", result.Added, result.Updated, result.SitesAdded))

	return web.Redirect(clientPath(input.ClientID))
}

// importProblems lists the first rows that are wrong, for the form.
func importProblems(problems []RowError) string {
	lines := []string{"Nothing was imported. Fix these rows and try again:"}
	for i, problem := range problems {
		if i == 10 {
			lines = append(lines, fmt.Sprintf("and %d more.", len(problems)-10))
			break
		}
		lines = append(lines, fmt.Sprintf("Row %d: %s", problem.Row, problem.Message))
	}

	return strings.Join(lines, "\n")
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
	visible, err := visibleAssets(r, user, ViewPermission)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Asset]().Scope(visible).With("site").WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	sites, err := model.Query[Site]().WhereEq("client_id", client.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	counts := map[int64]int{}
	for _, asset := range found {
		if asset.SiteID != nil {
			counts[*asset.SiteID]++
		}
	}
	siteRows := make([]map[string]any, len(sites))
	for i, site := range sites {
		siteRows[i] = siteRow(site, counts[site.ID])
	}
	canManage, err := mayWriteFor(r, user, client.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assets/ClientTab", inertia.Props{
		"client": client, "assets": rows(r, found, true), "sites": siteRows, "can_manage": canManage,
	})
}

// portalIndex handles GET /portal/assets: the contact's equipment that isn't retired, where it is,
// who uses it, and when its warranty ends. IP addresses and notes stay out.
func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalAssets); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}
	visible, err := visibleAssets(r, user, portalAssets)
	if err != nil {
		return web.Fail(err)
	}
	found, err := model.Query[Asset]().Scope(visible).With("site").WhereEq("portal_visible", true).
		WhereNe("status", string(Retired)).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assets/Portal", inertia.Props{"assets": rows(r, found, false)})
}
