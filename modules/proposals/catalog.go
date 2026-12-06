package proposals

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	proposal := func(status string, extra map[string]any) map[string]any {
		fields := map[string]any{
			"id": 5, "client_id": 7, "number": "P-00005", "title": "Office network refresh", "body": "## Scope\n\n...",
			"status": status, "expires_on": "2026-12-31", "due_days": 14, "total": "4800.00", "contract_id": 3,
			"quote_id": 9, "invoice_id": nil, "sent_at": "2026-12-01T15:00:00Z", "sent_by": 1, "viewed_at": nil,
			"answered_at": nil, "answered_by": nil, "accepted_name": nil, "accepted_ip": nil, "accepted_user_agent": nil,
			"decline_reason": nil,
		}
		for key, value := range extra {
			fields[key] = value
		}

		return fields
	}

	return []catalog.Kind{
		{
			Key:         "proposals.proposal_sent",
			Module:      "proposals",
			Label:       "Proposal sent",
			Description: "A proposal was sent to a client. quote_id is its pricing and contract_id its contract, when it has them.",
			Example:     map[string]any{"proposal": proposal("sent", nil)},
		},
		{
			Key:    "proposals.proposal_accepted",
			Module: "proposals",
			Label:  "Proposal accepted",
			Description: "A client accepted a proposal with a typed-name signature. contract is the contract it signed and " +
				"invoice the invoice its pricing issued; either is null when the proposal had none.",
			Example: map[string]any{
				"proposal": proposal("accepted", map[string]any{
					"invoice_id": 43, "answered_at": "2026-12-02T09:20:00Z", "answered_by": 12,
					"accepted_name": "Dana Whitfield", "accepted_ip": "203.0.113.24", "accepted_user_agent": "Mozilla/5.0",
				}),
				"contract": map[string]any{"id": 3, "number": "C-00003", "status": "signed", "signer_name": "Dana Whitfield"},
				"invoice":  map[string]any{"id": 43, "number": "INV-00043", "status": "open", "total": "4800.00", "due_on": "2026-12-16"},
			},
		},
		{
			Key:         "proposals.proposal_declined",
			Module:      "proposals",
			Label:       "Proposal declined",
			Description: "A client declined a proposal, with their reason if they gave one.",
			Example: map[string]any{"proposal": proposal("declined", map[string]any{
				"answered_at": "2026-12-02T09:20:00Z", "answered_by": 12, "decline_reason": "Over budget this quarter.",
			})},
		},
	}
}
