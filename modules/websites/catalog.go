package websites

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	website := map[string]any{
		"id": 4, "client_id": 7, "name": "Craft Coffee", "url": "https://craftcoffee.example", "host": "Cloudflare Pages",
		"stack": "Astro", "monitored": true, "portal_visible": true, "status": "down",
		"last_checked_at": "2027-01-12T14:05:00Z", "last_status_code": 502, "last_error": "Answered HTTP 502.",
		"down_since": "2027-01-12T14:05:00Z", "cert_expires_at": "2027-03-01T23:59:59Z", "cert_issuer": "Let's Encrypt",
		"cert_error": nil, "path": "/websites/4",
	}

	return []catalog.Kind{
		{
			Key: "websites.website_added", Module: "websites", Label: "Website added",
			Description: "A client website was added.",
			Example:     map[string]any{"website": website},
		},
		{
			Key: "websites.website_down", Module: "websites", Label: "Website went down",
			Description: "A monitored website failed two checks in a row. reason says what the last check found.",
			Example:     map[string]any{"website": website, "reason": "Answered HTTP 502."},
		},
		{
			Key: "websites.website_up", Module: "websites", Label: "Website came back up",
			Description: "A website that was down answered again. downtime_minutes is how long it was down.",
			Example:     map[string]any{"website": website, "downtime_minutes": 25},
		},
		{
			Key: "websites.certificate_expiring", Module: "websites", Label: "Website certificate expiring",
			Description: "A website's TLS certificate is 14, 7, or 1 days from expiry, or has expired (threshold 0).",
			Example:     map[string]any{"website": website, "days_left": 7, "threshold": 7},
		},
	}
}
