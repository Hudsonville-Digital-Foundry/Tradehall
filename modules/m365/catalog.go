package m365

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	tenant := map[string]any{
		"id": 3, "client_id": 7, "name": "Craft Coffee", "domain": "craftcoffee.onmicrosoft.com", "tenant_id": nil,
		"admin_access": "gdap", "gdap_expires_on": "2027-06-30", "portal_visible": true, "path": "/m365/3",
	}
	subscription := map[string]any{
		"id": 9, "tenant_id": 3, "product": "Microsoft 365 Business Premium", "sku": "SPB", "seats": 12, "assigned": 11,
		"term": "annual", "renews_on": "2027-02-01", "auto_renew": true, "agreement_id": 4, "bills_as": "users",
	}

	return []catalog.Kind{
		{
			Key: "m365.tenant_added", Module: "m365", Label: "Microsoft 365 tenant added",
			Description: "A client's Microsoft 365 tenant was added.",
			Example:     map[string]any{"tenant": tenant},
		},
		{
			Key: "m365.seats_changed", Module: "m365", Label: "Microsoft 365 seats changed",
			Description: "A subscription was added or its seat count changed. seats_before is 0 for a new subscription.",
			Example:     map[string]any{"tenant": tenant, "subscription": subscription, "seats_before": 10},
		},
		{
			Key: "m365.renewal_due", Module: "m365", Label: "Microsoft 365 renewal due",
			Description: "An annual or three-year subscription renews in 30, 7, or 1 days, the last chance to lower its seats.",
			Example:     map[string]any{"tenant": tenant, "subscription": subscription, "days_left": 30, "threshold": 30},
		},
		{
			Key: "m365.gdap_expiring", Module: "m365", Label: "GDAP relationship ending",
			Description: "The delegated admin relationship with a tenant ends in 30, 7, or 1 days, or has ended (threshold 0).",
			Example:     map[string]any{"tenant": tenant, "days_left": 7, "threshold": 7},
		},
	}
}
