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

	change := map[string]any{
		"id": 12, "client_id": 7, "website_id": 4, "title": "Add the holiday hours banner",
		"details": "Closed Dec 24 to 26, open late on the 23rd.", "status": "requested", "billing": nil,
		"estimate_hours": nil, "hours_logged": "0.00", "quote_id": nil, "preview_url": nil, "approved_at": nil, "live_at": nil,
		"path": "/website-changes/12", "website": map[string]any{"id": 4, "name": "Craft Coffee", "url": "https://craftcoffee.example"},
	}

	return []catalog.Kind{
		{
			Key: "websites.change_requested", Module: "websites", Label: "Website change requested",
			Description: "A client asked for a change to one of their websites, in the portal or through staff. by_client says which.",
			Example:     map[string]any{"change": change, "by_client": true},
		},
		{
			Key: "websites.change_quoted", Module: "websites", Label: "Website change quoted",
			Description: "A website change was priced with a quote, which went to the client to accept or decline.",
			Example:     map[string]any{"change": change, "quote": map[string]any{"id": 31, "number": "Q-00031", "total": "450.00"}},
		},
		{
			Key: "websites.change_started", Module: "websites", Label: "Website change started",
			Description: "Work on a website change started: staff took it on with plan hours, or the client accepted its quote.",
			Example:     map[string]any{"change": change},
		},
		{
			Key: "websites.preview_shared", Module: "websites", Label: "Website change preview shared",
			Description: "Staff sent the client a preview of a website change to approve or send back.",
			Example:     map[string]any{"change": change, "note": "The banner shows on every page."},
		},
		{
			Key: "websites.change_approved", Module: "websites", Label: "Website change approved",
			Description: "The client signed off on a website change's preview, so it's ready to go live.",
			Example:     map[string]any{"change": change, "note": nil},
		},
		{
			Key: "websites.revisions_requested", Module: "websites", Label: "Website change revisions requested",
			Description: "The client sent a website change's preview back with what to change.",
			Example:     map[string]any{"change": change, "body": "Can the banner be green instead?"},
		},
		{
			Key: "websites.change_published", Module: "websites", Label: "Website change went live",
			Description: "Staff marked an approved website change live.",
			Example:     map[string]any{"change": change, "note": nil},
		},
		{
			Key: "websites.change_commented", Module: "websites", Label: "Website change comment",
			Description: "Someone commented on a website change. internal comments are staff-only; by_client says who wrote it.",
			Example:     map[string]any{"change": change, "body": "Is this still on for Friday?", "internal": false, "by_client": true},
		},
		{
			Key: "websites.change_cancelled", Module: "websites", Label: "Website change cancelled",
			Description: "A website change was called off, or its quote declined (status declined). by_client says who.",
			Example:     map[string]any{"change": change, "reason": nil, "by_client": true},
		},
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
