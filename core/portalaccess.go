package core

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// PortalArea is one portal permission as Settings > Portal access shows it: who among a client's
// contacts it reaches.
type PortalArea struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Module string `json:"module"`
	Who    string `json:"who"`
	// SubBrands is true when a parent client's contacts also reach its sub-brands' records.
	SubBrands bool `json:"sub_brands"`
}

// PortalAccess lists every portal permission with the preset it is set to.
func PortalAccess(ctx context.Context) ([]PortalArea, error) {
	rows, err := model.Query[models.PortalPermission]().Get(ctx)
	if err != nil {
		return nil, err
	}
	saved := map[string]models.PortalPermission{}
	for _, row := range rows {
		saved[row.Permission] = row
	}

	areas := []PortalArea{}
	for _, module := range RegistryFrom(ctx).modules {
		for _, permission := range module.PortalPermissions() {
			area := PortalArea{Key: permission.Key, Label: permission.Label, Module: module.Manifest().Name, Who: access.PortalContacts}
			if row, ok := saved[permission.Key]; ok {
				conditions := []models.Condition{}
				if row.Conditions != nil {
					conditions = row.Conditions.V
				}
				area.Who, area.SubBrands = access.PortalPresetOf(row.Effect, conditions)
			}
			areas = append(areas, area)
		}
	}

	return areas, nil
}

// SetPortalAccess sets who among a client's contacts a portal permission reaches, and whether a
// parent client's contacts reach its sub-brands' records too. It returns false for a permission no
// installed module declares or a preset that isn't offered.
func SetPortalAccess(ctx context.Context, key, who string, subBrands bool) (bool, error) {
	known := slices.ContainsFunc(RegistryFrom(ctx).PortalPermissions(), func(p Permission) bool { return p.Key == key })
	effect, conditions, offered := access.PortalGrant(who, subBrands)
	if !known || !offered {
		return false, nil
	}

	if _, err := model.Query[models.PortalPermission]().WhereEq("permission", key).Delete(ctx); err != nil {
		return false, err
	}
	if who == access.PortalContacts && !subBrands {
		return true, nil
	}
	now := time.Now()
	row := models.PortalPermission{
		Permission: key, Effect: effect, Conditions: &db.JSON[[]models.Condition]{V: conditions},
		CreatedAt: now, UpdatedAt: now,
	}

	return true, model.Create(ctx, &row)
}

func portalAccessTools() []tools.Tool {
	whos := []string{access.PortalContacts, access.PortalBilling, access.PortalPrimary, access.PortalNobody}

	return []tools.Tool{
		{
			Name: "clients_get_portal_access", Module: "core", Title: "See what client contacts can open in the portal",
			Description: "Each part of the client portal (invoices, tickets, projects, and so on) with who among a " +
				"client's contacts can open it: contacts (every contact with a login), billing (billing contacts " +
				"only), primary (the primary contact only), nobody, or custom. sub_brands is true when a parent client's " +
				"contacts also see its sub-brands' records.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: access.Roles, Effect: tools.Read, Run: getPortalAccess,
		},
		{
			Name: "clients_set_portal_access", Module: "core", Title: "Change what client contacts can open in the portal",
			Description: "Set who among every client's contacts can open one part of the portal. key comes from " +
				"clients_get_portal_access. With sub_brands, a parent client's contacts also see its sub-brands' records " +
				"there. This changes what every client's contacts see, so confirm with the user first.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"key":        map[string]any{"type": "string"},
					"who":        map[string]any{"type": "string", "enum": whos},
					"sub_brands": map[string]any{"type": "boolean", "default": false},
				},
				"required": []string{"key", "who"},
			},
			Permission: access.Roles, Effect: tools.Write, Run: setPortalAccess,
		},
	}
}

func getPortalAccess(ctx context.Context, _ tools.Invocation) (any, error) {
	areas, err := PortalAccess(ctx)

	return map[string]any{"areas": areas}, err
}

type portalAccessChange struct {
	Key       string `json:"key"`
	Who       string `json:"who"`
	SubBrands bool   `json:"sub_brands"`
}

func setPortalAccess(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[portalAccessChange](call)
	if err != nil {
		return nil, err
	}
	ok, err := SetPortalAccess(ctx, input.Key, input.Who, input.SubBrands)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, tools.InvalidInput("Pass a key from clients_get_portal_access and who as contacts, billing, primary, or nobody.")
	}

	return getPortalAccess(ctx, call)
}
