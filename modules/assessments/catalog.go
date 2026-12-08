package assessments

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	assessment := map[string]any{
		"id": 9, "name": "Tech Checkup", "lead_id": 14, "client_id": nil, "company": "Lakeshore Insurance Agency",
		"performed_on": "2027-01-12", "status": "completed", "summary": "Solid network, but no tested backups and MFA is off for email.",
	}
	finding := map[string]any{
		"item_key": "backups_tested", "section": "Backups", "prompt": "Has a restore been tested in the last 6 months?",
		"risk": "high", "insurance": true, "finding": "Backups have never been test-restored.",
		"recommendation": "Run a test restore every quarter and keep a record of it.", "note": "Owner wasn't sure.",
	}

	return []catalog.Kind{
		{
			Key: "assessments.assessment_started", Module: "assessments", Label: "Checkup started",
			Description: "A Tech Checkup was started for a lead or client. client_id is null for a lead that isn't a client yet.",
			Example:     map[string]any{"assessment": assessment},
		},
		{
			Key: "assessments.assessment_completed", Module: "assessments", Label: "Checkup finished",
			Description: "A Tech Checkup was finished. findings lists every no or unsure answer, worst risk first, " +
				"and counts tallies them by risk. insurance marks what cyber insurance applications ask about.",
			Example: map[string]any{
				"assessment": assessment, "findings": []any{finding},
				"counts": map[string]any{"critical": 0, "high": 1, "medium": 0, "low": 0},
			},
		},
	}
}
