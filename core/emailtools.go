package core

import (
	"context"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/tools"
)

// emailTools read and change open and click tracking, as Settings > Email does.
func emailTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "email_get_tracking", Module: "core", Title: "Get email tracking",
			Description: "Whether Tradehall asks SendGrid to track opens and clicks on emails about invoices, quotes, " +
				"proposals, contracts, and ticket replies, and whether that can work with how email is sent (reason " +
				"says what's missing). Each record's own tool lists its emails' opens and clicks.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: access.Email,
			Effect:     tools.Read,
			Run:        getEmailTracking,
		},
		{
			Name: "email_set_tracking", Module: "core", Title: "Turn email tracking on or off",
			Description: "Turn SendGrid open tracking (a tiny image in the email) and click tracking (links go through " +
				"SendGrid first) on or off for emails about invoices, quotes, proposals, contracts, and ticket replies. " +
				"Sign-in emails are never tracked. It needs email sent through SendGrid with delivery events on. Opens " +
				"are estimates: Apple Mail loads images for privacy without anyone reading, and Gmail caches them.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"opens":  map[string]any{"type": "boolean"},
					"clicks": map[string]any{"type": "boolean"},
				},
				"required": []string{"opens", "clicks"},
			},
			Permission: access.Email,
			Effect:     tools.Write,
			Run:        setEmailTracking,
		},
	}
}

func getEmailTracking(ctx context.Context, _ tools.Invocation) (any, error) {
	return mailers.CurrentTracking(ctx)
}

func setEmailTracking(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[mailers.TrackingSettings](call)
	if err != nil {
		return nil, err
	}
	warning, err := mailers.SaveTracking(ctx, input)
	if err != nil {
		return nil, err
	}
	tracking, err := mailers.CurrentTracking(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"tracking": tracking, "warning": warning}, nil
}
