package contracts

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	contract := func(status string, extra map[string]any) map[string]any {
		fields := map[string]any{
			"id": 3, "client_id": 7, "number": "C-00003", "title": "Managed IT services agreement",
			"body": "## Services\n\n...", "status": status, "sent_at": "2026-12-01T15:00:00Z", "sent_by": 1,
			"viewed_at": nil, "signed_at": nil, "signer_id": nil, "signer_name": nil, "signer_email": nil,
			"signer_ip": nil, "signer_user_agent": nil, "document_hash": nil, "declined_at": nil, "decline_reason": nil,
		}
		for key, value := range extra {
			fields[key] = value
		}

		return map[string]any{"contract": fields}
	}

	return []catalog.Kind{
		{
			Key:         "contracts.contract_sent",
			Module:      "contracts",
			Label:       "Contract sent",
			Description: "A contract was sent to a client to sign, on its own or with a proposal.",
			Example:     contract("sent", nil),
		},
		{
			Key:         "contracts.contract_signed",
			Module:      "contracts",
			Label:       "Contract signed",
			Description: "A client signed a contract. signer_name is the name they typed; document_hash is the SHA-256 of the signed text.",
			Example: contract("signed", map[string]any{
				"viewed_at": "2026-12-02T09:12:00Z", "signed_at": "2026-12-02T09:20:00Z", "signer_id": 12,
				"signer_name": "Dana Whitfield", "signer_email": "dana@example.com", "signer_ip": "203.0.113.24",
				"signer_user_agent": "Mozilla/5.0", "document_hash": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
			}),
		},
		{
			Key:         "contracts.contract_declined",
			Module:      "contracts",
			Label:       "Contract declined",
			Description: "A client declined a contract, with their reason if they gave one.",
			Example:     contract("declined", map[string]any{"declined_at": "2026-12-02T09:20:00Z", "decline_reason": "We need a 60-day notice period."}),
		},
	}
}
