package workspace

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	customer := map[string]any{
		"id": 3, "client_id": 7, "name": "Craft Coffee", "domain": "craftcoffee.com", "google_id": "C01abc23d",
		"admin_email": "admin@craftcoffee.com", "portal_visible": true, "path": "/workspace/3",
	}
	subscription := map[string]any{
		"id": 9, "customer_id": 3, "product": "Google Workspace Business Standard", "sku": "1010020028", "seats": 8, "assigned": 7,
		"plan": "annual", "renews_on": "2027-02-01", "auto_renew": true, "agreement_id": 4, "bills_as": "users",
	}

	return []catalog.Kind{
		{
			Key: "workspace.customer_added", Module: "workspace", Label: "Google Workspace account added",
			Description: "A client's Google Workspace account was added.",
			Example:     map[string]any{"customer": customer},
		},
		{
			Key: "workspace.seats_changed", Module: "workspace", Label: "Google Workspace seats changed",
			Description: "A subscription was added or its seat count changed. seats_before is 0 for a new subscription.",
			Example:     map[string]any{"customer": customer, "subscription": subscription, "seats_before": 6},
		},
		{
			Key: "workspace.renewal_due", Module: "workspace", Label: "Google Workspace renewal due",
			Description: "An annual plan renews in 30, 7, or 1 days, the last chance to lower its seats.",
			Example:     map[string]any{"customer": customer, "subscription": subscription, "days_left": 30, "threshold": 30},
		},
	}
}
