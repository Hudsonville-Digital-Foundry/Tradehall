package onepassword

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	account := map[string]any{
		"id": 2, "client_id": 7, "name": "Creekside Shores", "sign_in_address": "creekside.1password.com", "plan": "business",
		"seats": 12, "active_users": 11, "agreement_id": 4, "bills_as": "line", "line": "1Password Business", "path": "/1password/2",
	}

	return []catalog.Kind{
		{
			Key: "onepassword.account_added", Module: "onepassword", Label: "1Password account added",
			Description: "A client's 1Password account was added.",
			Example:     map[string]any{"account": account},
		},
		{
			Key: "onepassword.seats_changed", Module: "onepassword", Label: "1Password seats changed",
			Description: "An account's paid seats changed, by hand or by a sync that follows active users.",
			Example:     map[string]any{"account": account, "seats_before": 10},
		},
	}
}
