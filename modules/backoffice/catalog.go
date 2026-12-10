package backoffice

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	cost := map[string]any{
		"id": 6, "account_id": 2, "account": "DigitalOcean", "name": "Portal droplet", "category": "hosting", "amount": "18.00",
		"cadence": "monthly", "status": "running", "kind": "overhead", "client_id": nil, "client": nil,
		"starts_on": "2026-12-06", "next_charge_on": nil, "monthly_amount": "18.00", "path": "/backoffice/costs/6/edit",
	}
	renewal := map[string]any{}
	for key, value := range cost {
		renewal[key] = value
	}
	renewal["id"], renewal["account"], renewal["name"], renewal["category"] = 9, "Cloudflare", "hudsonvilledigital.com", "domains"
	renewal["amount"], renewal["cadence"], renewal["next_charge_on"], renewal["monthly_amount"] = "10.44", "yearly", "2027-01-09", "0.87"
	renewal["path"] = "/backoffice/costs/9/edit"

	return []catalog.Kind{
		{
			Key: "backoffice.cost_added", Module: "backoffice", Label: "Business cost added",
			Description: "Staff or a tool added something the business itself pays for. Imports add costs without this event.",
			Example:     map[string]any{"cost": cost},
		},
		{
			Key: "backoffice.charge_coming", Module: "backoffice", Label: "Business renewal coming",
			Description: "One of the business's own yearly renewals or one-time charges is 30, 7, or 1 days away.",
			Example:     map[string]any{"cost": renewal, "days_left": 30},
		},
		{
			Key: "backoffice.bank_charges_to_review", Module: "backoffice", Label: "Bank charges to review",
			Description: "A sync of a linked bank account found new charges that no rule or budget line explains, so someone should mark them business or personal.",
			Example: map[string]any{
				"bank_account": map[string]any{"id": 1, "institution": "Chase", "name": "Total Checking", "last4": "6789"},
				"new_charges":  3, "path": "/backoffice/bank",
			},
		},
	}
}
