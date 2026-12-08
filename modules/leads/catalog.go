package leads

import (
	"context"

	"go.laravel.com/model"

	"tradehall/core/catalog"
)

func catalogKinds() []catalog.Kind {
	lead := func(stage string, extra map[string]any) map[string]any {
		fields := map[string]any{
			"id": 12, "company": "Lakeshore Insurance Group", "contact_name": "Dana Whitfield", "email": "dana@lakeshore.example",
			"phone": "616-555-0142", "stage": stage, "source": "referral", "partner_id": 3, "client_id": nil,
			"follow_up_on": "2026-12-12", "notes": "Cyber insurance renewal asks for MFA and backups.", "lost_reason": nil,
			"stage_changed_at": "2026-12-08T15:00:00Z", "converted_at": nil, "created_by": 1,
		}
		for key, value := range extra {
			fields[key] = value
		}

		return fields
	}
	partner := map[string]any{"id": 3, "name": "Pat Kowalski", "company": "Kowalski Agency", "kind": "insurance"}

	return []catalog.Kind{
		{
			Key: "leads.lead_created", Module: "leads", Label: "Lead added",
			Description: "A new lead came in. partner is who referred them, or null.",
			Example:     map[string]any{"lead": lead("new", nil), "partner": partner},
		},
		{
			Key: "leads.lead_stage_changed", Module: "leads", Label: "Lead moved",
			Description: "A lead moved to another stage: new, checkup_booked, checkup_done, proposal_sent, or lost. " +
				"from is the stage it left. Becoming a client fires leads.lead_converted instead.",
			Example: map[string]any{"lead": lead("checkup_booked", nil), "from": "new", "partner": partner},
		},
		{
			Key: "leads.lead_converted", Module: "leads", Label: "Lead became a client",
			Description: "A lead was won and became a client, new or existing.",
			Example: map[string]any{
				"lead":    lead("won", map[string]any{"client_id": 7, "converted_at": "2026-12-20T15:00:00Z", "follow_up_on": nil}),
				"client":  map[string]any{"id": 7, "name": "Lakeshore Insurance Group", "email": "dana@lakeshore.example"},
				"partner": partner,
			},
		},
	}
}

func publishCreated(ctx context.Context, e LeadCreated) error {
	return catalog.Publish(ctx, "leads.lead_created", nil, map[string]any{"lead": e.Lead, "partner": partnerOf(ctx, e.Lead)})
}

func publishMoved(ctx context.Context, e LeadMoved) error {
	return catalog.Publish(ctx, "leads.lead_stage_changed", e.Lead.ClientID, map[string]any{
		"lead": e.Lead, "from": e.From, "partner": partnerOf(ctx, e.Lead),
	})
}

func publishConverted(ctx context.Context, e LeadConverted) error {
	return catalog.Publish(ctx, "leads.lead_converted", &e.Client.ID, map[string]any{
		"lead": e.Lead, "client": e.Client, "partner": partnerOf(ctx, e.Lead),
	})
}

func partnerOf(ctx context.Context, lead Lead) *Partner {
	if lead.PartnerID == nil {
		return nil
	}
	partner, err := model.Find[Partner](ctx, *lead.PartnerID)
	if err != nil {
		return nil
	}

	return &partner
}
