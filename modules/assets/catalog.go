package assets

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	asset := map[string]any{
		"id": 14, "client_id": 7, "site_id": 2, "site": "Main office", "name": "Front desk PC", "kind": "workstation",
		"status": "in_use", "manufacturer": "Dell", "model": "OptiPlex 7010", "serial": "5XK2Q73", "assigned_to": "Front desk",
		"purchased_on": "2024-03-04", "warranty_ends_on": "2027-03-04", "portal_visible": true, "path": "/assets/14",
	}

	return []catalog.Kind{
		{
			Key: "assets.asset_added", Module: "assets", Label: "Asset added",
			Description: "One of a client's assets was added by hand or by a tool. Imports record one activity entry instead.",
			Example:     map[string]any{"asset": asset},
		},
		{
			Key: "assets.warranty_ending", Module: "assets", Label: "Asset warranty ending",
			Description: "An asset in use or kept as a spare has a warranty that ends in 30 or 7 days, or has ended (threshold 0).",
			Example:     map[string]any{"asset": asset, "days_left": 30, "threshold": 30},
		},
	}
}
