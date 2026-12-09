package assets

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}
	text := map[string]any{"type": "string"}
	day := map[string]any{"type": "string", "description": "A date such as 2027-06-30."}
	asset := map[string]any{
		"client_id":        id,
		"site_id":          map[string]any{"type": "integer", "description": "One of the client's sites, from assets_list_sites. 0 clears it."},
		"name":             map[string]any{"type": "string", "description": "What staff call it, such as a hostname or \"Front desk PC\"."},
		"kind":             map[string]any{"type": "string", "enum": kinds},
		"status":           map[string]any{"type": "string", "enum": statuses},
		"manufacturer":     text,
		"model":            text,
		"serial":           map[string]any{"type": "string", "description": "Serial number or service tag."},
		"assigned_to":      map[string]any{"type": "string", "description": "Who uses it, such as a person's name or a role."},
		"purchased_on":     day,
		"warranty_ends_on": day,
		"ip_address":       text,
		"notes":            map[string]any{"type": "string", "description": "Staff-only notes. Never put passwords here."},
		"portal_visible":   map[string]any{"type": "boolean", "description": "Show it in the client's portal. Defaults to true."},
	}
	site := map[string]any{
		"client_id": id,
		"name":      map[string]any{"type": "string", "description": "Such as Main office or Holland shop."},
		"address":   text,
		"notes":     text,
	}

	return []tools.Tool{
		{
			Name: "assets_list", Module: "assets", Title: "List client assets",
			Description: "Client equipment with site, serial, who uses it, and warranty end. Filter by client_id, site_id, kind, status, " +
				"query (matches name, serial, model, or assigned_to), or warranty_within_days for warranties that end within that many days or already have.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id": id, "site_id": id, "kind": asset["kind"], "status": asset["status"], "query": text,
				"warranty_within_days": map[string]any{"type": "integer", "minimum": 0},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "assets_get", Module: "assets", Title: "Get a client asset",
			Description: "One asset with its notes.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"asset_id": id}, "required": []string{"asset_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "assets_create", Module: "assets", Title: "Add a client asset",
			Description: "Record one of a client's assets. It shows in the client's portal unless portal_visible is false.",
			Schema:      map[string]any{"type": "object", "properties": asset, "required": []string{"client_id", "name"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "assets_update", Module: "assets", Title: "Change a client asset",
			Description: "Change an asset's details, retire it, or move it to another client (which clears its site). Send only the fields to change.",
			Schema:      map[string]any{"type": "object", "properties": with("asset_id", asset), "required": []string{"asset_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "assets_import", Module: "assets", Title: "Import client assets from CSV",
			Description: "Import a client's assets from CSV text whose first row names the columns: Name (required), Type, Status, Site, " +
				"Manufacturer, Model, Serial, Assigned to, Purchased, Warranty ends, IP address, Notes. A row whose serial matches " +
				"one of the client's assets updates it; sites are matched by name and added when new. When any row is wrong, nothing is saved and every problem is returned.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"client_id": id, "csv": text}, "required": []string{"client_id", "csv"}},
			Permission: ManagePermission, Effect: tools.Write, Run: importTool,
		},
		{
			Name: "assets_list_sites", Module: "assets", Title: "List client sites",
			Description: "A client's sites (offices, shops) with how many assets each has.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"client_id": id}, "required": []string{"client_id"}},
			Permission:  ViewPermission, Effect: tools.Read, Run: listSitesTool,
		},
		{
			Name: "assets_create_site", Module: "assets", Title: "Add a client site",
			Description: "Record one of a client's locations, so assets can be placed there.",
			Schema:      map[string]any{"type": "object", "properties": site, "required": []string{"client_id", "name"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: createSiteTool,
		},
		{
			Name: "assets_update_site", Module: "assets", Title: "Change a client site",
			Description: "Rename a site or change its address or notes. Send only the fields to change.",
			Schema:      map[string]any{"type": "object", "properties": with("site_id", site), "required": []string{"site_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: updateSiteTool,
		},
	}
}

func with(key string, properties map[string]any) map[string]any {
	out := map[string]any{key: map[string]any{"type": "integer"}}
	for k, v := range properties {
		if k != "client_id" || key == "asset_id" {
			out[k] = v
		}
	}

	return out
}

type listRequest struct {
	ClientID           *int64  `json:"client_id"`
	SiteID             *int64  `json:"site_id"`
	Kind               *string `json:"kind"`
	Status             *string `json:"status"`
	Query              *string `json:"query"`
	WarrantyWithinDays *int    `json:"warranty_within_days"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listRequest](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Asset]().With("client").With("site").OrderBy("name")
	if call.User != nil {
		visible, err := visibleAssets(ctx, call.User, ViewPermission)
		if err != nil {
			return nil, err
		}
		query = query.Scope(visible)
	}
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.SiteID != nil {
		query = query.WhereEq("site_id", *input.SiteID)
	}
	if input.Kind != nil {
		query = query.WhereEq("kind", *input.Kind)
	}
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	if input.Query != nil && strings.TrimSpace(*input.Query) != "" {
		pattern := "%" + strings.ToLower(strings.TrimSpace(*input.Query)) + "%"
		query = query.WhereGroup(func(q *model.Builder[Asset]) *model.Builder[Asset] {
			return q.WhereLike("name", pattern, false).OrWhereLike("serial", pattern, false).
				OrWhereLike("model", pattern, false).OrWhereLike("assigned_to", pattern, false)
		})
	}
	if input.WarrantyWithinDays != nil {
		query = query.WhereNotNull("warranty_ends_on").WhereLe("warranty_ends_on", date.Today(ctx).AddDays(max(*input.WarrantyWithinDays, 0)))
	}
	found, err := query.Limit(500).Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"assets": rows(ctx, found, true)}, nil
}

type assetRequest struct {
	AssetID        int64      `json:"asset_id"`
	ClientID       *int64     `json:"client_id"`
	SiteID         *int64     `json:"site_id"`
	Name           *string    `json:"name"`
	Kind           *string    `json:"kind"`
	Status         *string    `json:"status"`
	Manufacturer   *string    `json:"manufacturer"`
	Model          *string    `json:"model"`
	Serial         *string    `json:"serial"`
	AssignedTo     *string    `json:"assigned_to"`
	PurchasedOn    *date.Date `json:"purchased_on"`
	WarrantyEndsOn *date.Date `json:"warranty_ends_on"`
	IPAddress      *string    `json:"ip_address"`
	Notes          *string    `json:"notes"`
	PortalVisible  *bool      `json:"portal_visible"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[assetRequest](call)
	if err != nil {
		return nil, err
	}
	asset, err := toolAsset(ctx, call.User, input.AssetID, ViewPermission)
	if err != nil {
		return nil, err
	}

	return detail(ctx, asset), nil
}

func detail(ctx context.Context, asset Asset) map[string]any {
	out := row(ctx, asset, true)
	out["notes"] = asset.Notes

	return map[string]any{"asset": out}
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

func apply(in assetRequest, details Details) Details {
	if in.SiteID != nil {
		details.SiteID = in.SiteID
		if *in.SiteID == 0 {
			details.SiteID = nil
		}
	}
	if in.Name != nil {
		details.Name = *in.Name
	}
	if in.Kind != nil {
		details.Kind = Kind(*in.Kind)
	}
	if in.Status != nil {
		details.Status = Status(*in.Status)
	}
	for _, pair := range [][2]**string{
		{&details.Manufacturer, &in.Manufacturer}, {&details.Model, &in.Model}, {&details.Serial, &in.Serial},
		{&details.AssignedTo, &in.AssignedTo}, {&details.IPAddress, &in.IPAddress}, {&details.Notes, &in.Notes},
	} {
		if *pair[1] != nil {
			*pair[0] = *pair[1]
		}
	}
	if in.PurchasedOn != nil {
		details.PurchasedOn = in.PurchasedOn
	}
	if in.WarrantyEndsOn != nil {
		details.WarrantyEndsOn = in.WarrantyEndsOn
	}
	if in.PortalVisible != nil {
		details.PortalVisible = *in.PortalVisible
	}

	return details
}

func checkDetails(details Details) error {
	switch {
	case strings.TrimSpace(details.Name) == "" || len(details.Name) > 255:
		return tools.InvalidInput("name is required, 255 characters at most.")
	case !slices.Contains(kinds, string(details.Kind)):
		return tools.InvalidInput("kind must be one of " + strings.Join(kinds, ", ") + ".")
	case !slices.Contains(statuses, string(details.Status)):
		return tools.InvalidInput("status must be in_use, spare, or retired.")
	}

	return nil
}

func siteProblem(err error) error {
	if errors.Is(err, ErrOtherClientsSite) {
		return tools.InvalidInput("site_id isn't one of this client's sites; see assets_list_sites.")
	}

	return err
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[assetRequest](call)
	if err != nil {
		return nil, err
	}
	if input.ClientID == nil {
		return nil, tools.InvalidInput("client_id is required.")
	}
	details := apply(input, Details{Kind: "other", Status: InUse, PortalVisible: true})
	if err := checkDetails(details); err != nil {
		return nil, err
	}
	if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
		return nil, err
	}
	asset, err := Add(ctx, *input.ClientID, details, call.User)
	if err != nil {
		return nil, siteProblem(err)
	}

	return detail(ctx, asset), nil
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[assetRequest](call)
	if err != nil {
		return nil, err
	}
	asset, err := toolAsset(ctx, call.User, input.AssetID, ManagePermission)
	if err != nil {
		return nil, err
	}
	details := apply(input, detailsOf(asset))
	if err := checkDetails(details); err != nil {
		return nil, err
	}
	if input.ClientID != nil && *input.ClientID != asset.ClientID {
		if err := clientFor(ctx, call.User, *input.ClientID); err != nil {
			return nil, err
		}
		if asset, err = MoveTo(ctx, asset, *input.ClientID); err != nil {
			return nil, err
		}
		if input.SiteID == nil {
			details.SiteID = nil
		}
	}
	if asset, err = Change(ctx, asset, details); err != nil {
		return nil, siteProblem(err)
	}

	return detail(ctx, asset), nil
}

func importTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		ClientID int64  `json:"client_id"`
		CSV      string `json:"csv"`
	}](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.CSV) == "" {
		return nil, tools.InvalidInput("csv is required.")
	}
	if err := clientFor(ctx, call.User, input.ClientID); err != nil {
		return nil, err
	}

	return Import(ctx, input.ClientID, input.CSV, call.User)
}

type siteRequest struct {
	SiteID   int64   `json:"site_id"`
	ClientID int64   `json:"client_id"`
	Name     *string `json:"name"`
	Address  *string `json:"address"`
	Notes    *string `json:"notes"`
}

func listSitesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[siteRequest](call)
	if err != nil {
		return nil, err
	}
	if call.User != nil {
		if allowed, err := access.MayUseForClient(ctx, call.User, ViewPermission, input.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.NotFound("client")
		}
	}
	sites, err := model.Query[Site]().WhereEq("client_id", input.ClientID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	found, err := model.Query[Asset]().WhereEq("client_id", input.ClientID).WhereNotNull("site_id").Get(ctx)
	if err != nil {
		return nil, err
	}
	counts := map[int64]int{}
	for _, asset := range found {
		counts[*asset.SiteID]++
	}
	out := make([]map[string]any, len(sites))
	for i, site := range sites {
		out[i] = siteRow(site, counts[site.ID])
	}

	return map[string]any{"sites": out}, nil
}

func createSiteTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[siteRequest](call)
	if err != nil {
		return nil, err
	}
	if input.Name == nil || strings.TrimSpace(*input.Name) == "" {
		return nil, tools.InvalidInput("name is required.")
	}
	if err := clientFor(ctx, call.User, input.ClientID); err != nil {
		return nil, err
	}
	site, err := AddSite(ctx, input.ClientID, SiteDetails{Name: *input.Name, Address: input.Address, Notes: input.Notes}, call.User)
	if err != nil {
		return nil, err
	}

	return map[string]any{"site": siteRow(site, 0)}, nil
}

func updateSiteTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[siteRequest](call)
	if err != nil {
		return nil, err
	}
	site, err := toolSite(ctx, call.User, input.SiteID, ManagePermission)
	if err != nil {
		return nil, err
	}
	details := SiteDetails{Name: site.Name, Address: site.Address, Notes: site.Notes}
	if input.Name != nil {
		if strings.TrimSpace(*input.Name) == "" {
			return nil, tools.InvalidInput("name can't be empty.")
		}
		details.Name = *input.Name
	}
	if input.Address != nil {
		details.Address = input.Address
	}
	if input.Notes != nil {
		details.Notes = input.Notes
	}
	if site, err = ChangeSite(ctx, site, details); err != nil {
		return nil, err
	}

	return map[string]any{"site": siteRow(site, 0)}, nil
}
