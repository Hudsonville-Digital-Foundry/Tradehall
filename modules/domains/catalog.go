package domains

import "tradehall/core/catalog"

func exampleDomain(extra map[string]any) map[string]any {
	domain := map[string]any{
		"id": 4, "name": "whitfieldinsurance.com", "client_id": 7, "registrar": "cloudflare", "status": "active",
		"registered_on": "2021-03-14", "expires_on": "2027-03-14", "auto_renew": false, "locked": true,
		"privacy_mode": "redaction", "zone_status": "active", "name_servers": []string{"ada.ns.cloudflare.com", "bob.ns.cloudflare.com"},
		"original_registrar": nil, "ssl_mode": "strict", "dnssec": "active", "dns_record_count": 12,
		"account_name": "McNees Media", "registrant": "Whitfield Insurance LLC", "portal_visible": true,
		"missing_since": nil, "url": "/domains/4",
	}
	for key, value := range extra {
		domain[key] = value
	}

	return domain
}

func catalogKinds() []catalog.Kind {
	return []catalog.Kind{
		{
			Key: "domains.domain_expiring", Module: "domains", Label: "Domain expiring",
			Description: "A domain's expiry date crossed one of the reminder thresholds in Settings > Domains. " +
				"days_left is the days until it expires and threshold the reminder that fired, such as 30. " +
				"It fires once per threshold for each expiry date; auto_renew says whether Cloudflare will renew it.",
			Example: map[string]any{"domain": exampleDomain(map[string]any{"expires_on": "2027-01-05"}), "days_left": 30, "threshold": 30},
		},
		{
			Key: "domains.domain_expired", Module: "domains", Label: "Domain expired",
			Description: "A domain's expiry date passed without a renewal reaching Tradehall. It fires once per expiry date.",
			Example:     map[string]any{"domain": exampleDomain(map[string]any{"expires_on": "2026-12-01", "status": "expired"})},
		},
		{
			Key: "domains.domain_changed", Module: "domains", Label: "Domain changed",
			Description: "A sync saw a domain's registrar, status, expiry date, auto-renew, transfer lock, nameservers, " +
				"or zone status change. changes holds each field's from and to; a later expires_on usually means it renewed.",
			Example: map[string]any{
				"domain":  exampleDomain(map[string]any{"auto_renew": false}),
				"changes": map[string]any{"auto_renew": map[string]any{"from": true, "to": false}},
			},
		},
		{
			Key: "domains.domain_renewed", Module: "domains", Label: "Domain renewed",
			Description: "A domain's expiry date moved forward. years is how many years were added. billed says whether " +
				"amount went to the client's next invoice; skipped says why not, such as renewal billing being off.",
			Example: map[string]any{
				"domain": exampleDomain(map[string]any{"expires_on": "2028-03-14"}), "from_date": "2027-03-14",
				"years": 1, "amount": "24.00", "billed": true, "skipped": nil,
			},
		},
		{
			Key: "domains.domain_found", Module: "domains", Label: "Domain found",
			Description: "A sync found a domain Tradehall didn't know, such as a new registration. client_id is null " +
				"until staff assign it.",
			Example: map[string]any{"domain": exampleDomain(map[string]any{"client_id": nil, "portal_visible": false})},
		},
		{
			Key: "domains.domain_assigned", Module: "domains", Label: "Domain assigned to a client",
			Description: "Staff assigned a domain to a client or moved it to another. previous_client_id is the client it left, if any.",
			Example:     map[string]any{"domain": exampleDomain(nil), "previous_client_id": nil},
		},
	}
}
