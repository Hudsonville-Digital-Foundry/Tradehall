package domains

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "domains_list", Module: "domains", Title: "List domains",
			Description: "List the domains synced from Cloudflare, soonest expiry first, with registrar, expiry date, " +
				"auto-renew, transfer lock, nameservers, and the client each belongs to. registrar is \"cloudflare\" " +
				"for Cloudflare Registrar domains, or \"other\" for domains whose DNS is on Cloudflare but whose " +
				"registration is elsewhere. Filter by client, by expiring within a number of days, or unassigned.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"client_id":            id,
				"expiring_within_days": map[string]any{"type": "integer", "minimum": 0, "maximum": 3650},
				"unassigned":           map[string]any{"type": "boolean"},
				"name_contains":        map[string]any{"type": "string"},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "domains_get", Module: "domains", Title: "Get a domain",
			Description: "One domain by domain_id or name, with its registration, zone, SSL mode, DNSSEC, and DNS records.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"domain_id": id,
				"name":      map[string]any{"type": "string", "description": "Such as example.com."},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "domains_assign", Module: "domains", Title: "Assign a domain to a client",
			Description: "Assign a domain to a client, or pass client_id null to unassign it. portal_visible shows it " +
				"to the client's contacts in the portal, with the sections chosen on the domain's page.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"domain_id":      id,
					"client_id":      map[string]any{"type": []string{"integer", "null"}},
					"portal_visible": map[string]any{"type": "boolean"},
				},
				"required": []string{"domain_id", "client_id"},
			},
			Permission: ManagePermission, Effect: tools.Write, Run: assignTool,
		},
		{
			Name: "domains_sync", Module: "domains", Title: "Sync domains from Cloudflare",
			Description: "Queue a sync of every connected Cloudflare account now, instead of waiting for the next " +
				"scheduled one. It only reads Cloudflare. Results show on the domains list in a minute or so.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: ManagePermission, Effect: tools.Write, Run: syncTool,
		},
	}
}

type listInput struct {
	ClientID           *int64  `json:"client_id"`
	ExpiringWithinDays *int    `json:"expiring_within_days"`
	Unassigned         bool    `json:"unassigned"`
	NameContains       *string `json:"name_contains"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[listInput](call)
	if err != nil {
		return nil, err
	}

	visible, err := visibleDomains(ctx, call.User, ViewPermission)
	if err != nil {
		return nil, err
	}
	query := model.Query[Domain]().Scope(visible).With("client").OrderByRaw("expires_on is null").OrderBy("expires_on").OrderBy("name").Limit(200)
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Unassigned {
		query = query.WhereNull("client_id")
	}
	if input.ExpiringWithinDays != nil {
		query = query.WhereNotNull("expires_on").Where("expires_on", "<=", date.Today(ctx).AddDays(*input.ExpiringWithinDays))
	}
	if input.NameContains != nil && strings.TrimSpace(*input.NameContains) != "" {
		query = query.WhereLike("name", "%"+strings.ToLower(strings.TrimSpace(*input.NameContains))+"%", false)
	}
	found, err := query.Get(ctx)
	if err != nil {
		return nil, err
	}

	today := date.Today(ctx)
	list := make([]map[string]any, len(found))
	for i, domain := range found {
		row := payload(domain)
		if left, ok := domain.DaysLeft(today); ok {
			row["days_left"] = left
		}
		if domain.Client != nil {
			row["client_name"] = domain.Client.Name
		}
		list[i] = row
	}

	return map[string]any{"domains": list}, nil
}

type lookup struct {
	DomainID *int64  `json:"domain_id"`
	Name     *string `json:"name"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[lookup](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Domain]().With("client")
	switch {
	case input.DomainID != nil:
		query = query.WhereEq("id", *input.DomainID)
	case input.Name != nil:
		query = query.WhereEq("name", strings.ToLower(strings.TrimSpace(*input.Name)))
	default:
		return nil, tools.InvalidInput("Pass domain_id or name.")
	}
	domain, err := query.First(ctx)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("domain")
	}
	if err != nil {
		return nil, err
	}
	if err := reachable(ctx, call.User, ViewPermission, domain); err != nil {
		return nil, err
	}

	out := payload(domain)
	out["dns_records"] = domain.DNSRecords.V
	out["notes"] = domain.Notes
	out["portal_fields"] = domain.PortalFields.V
	if domain.Client != nil {
		out["client_name"] = domain.Client.Name
	}

	return map[string]any{"domain": out}, nil
}

type assignInput struct {
	DomainID      int64  `json:"domain_id"`
	ClientID      *int64 `json:"client_id"`
	PortalVisible *bool  `json:"portal_visible"`
}

func assignTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[assignInput](call)
	if err != nil {
		return nil, err
	}
	domain, err := model.Find[Domain](ctx, input.DomainID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("domain")
	}
	if err != nil {
		return nil, err
	}
	if err := reachable(ctx, call.User, ManagePermission, domain); err != nil {
		return nil, err
	}
	if input.ClientID != nil {
		if _, err := model.Find[models.Client](ctx, *input.ClientID); db.IsNotFound(err) {
			return nil, tools.NotFound("client")
		} else if err != nil {
			return nil, err
		}
		if allowed, err := mayAssignTo(ctx, call.User, input.ClientID); err != nil {
			return nil, err
		} else if !allowed {
			return nil, tools.NotFound("client")
		}
	}
	visible := domain.PortalVisible
	if input.PortalVisible != nil {
		visible = *input.PortalVisible
	} else if input.ClientID != nil && (domain.ClientID == nil || *domain.ClientID != *input.ClientID) {
		visible = true
	}
	if input.ClientID == nil {
		visible = false
	}

	updated, err := Assign(ctx, domain, input.ClientID, visible, call.User)
	if err != nil {
		return nil, err
	}

	return map[string]any{"domain": payload(updated)}, nil
}

func syncTool(ctx context.Context, call tools.Invocation) (any, error) {
	queued, err := QueueAll(ctx, "manual", &call.User.ID)
	if err != nil {
		return nil, err
	}
	if len(queued) == 0 {
		return nil, tools.InvalidInput("No Cloudflare account is connected. An owner connects one in Settings > Domains.")
	}

	return map[string]any{"queued_syncs": len(queued)}, nil
}
