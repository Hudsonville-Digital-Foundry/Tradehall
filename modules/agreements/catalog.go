package agreements

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	agreement := map[string]any{
		"id": 12, "client_id": 7, "plan_id": 2, "name": "Essentials", "pricing": "per_user", "price": "65.00",
		"quantity": 8, "included_hours": "2.00", "starts_on": "2027-01-01", "ends_on": nil,
		"next_bill_on": "2027-02-01", "monthly_amount": "560.00", "status": "active",
	}
	before := map[string]any{}
	for key, value := range agreement {
		before[key] = value
	}
	before["quantity"], before["monthly_amount"] = 7, "495.00"
	bill := map[string]any{
		"id": 31, "agreement_id": 12, "period_start": "2027-01-01", "period_end": "2027-01-31", "amount": "560.00",
		"hours_used": "3.50", "hours_covered": "2.00", "credit": "250.00", "invoice_id": 140, "invoice_number": "INV-0140",
	}

	return []catalog.Kind{
		{
			Key: "agreements.agreement_started", Module: "agreements", Label: "Agreement started",
			Description: "A client was put on an agreement. monthly_amount is the plan and its add-ons before covered hours.",
			Example:     map[string]any{"agreement": agreement},
		},
		{
			Key: "agreements.agreement_changed", Module: "agreements", Label: "Agreement changed",
			Description: "An agreement's terms changed, such as its user count or price. before holds the old terms.",
			Example:     map[string]any{"agreement": agreement, "before": before},
		},
		{
			Key: "agreements.agreement_ended", Module: "agreements", Label: "Agreement ended",
			Description: "An agreement was given an end date. It bills no month that starts after ends_on.",
			Example:     map[string]any{"agreement": agreement},
		},
		{
			Key: "agreements.agreement_billed", Module: "agreements", Label: "Agreement billed",
			Description: "An agreement billed a month on one invoice with the client's unbilled support time. " +
				"hours_covered is the time the plan included, credited back on the invoice.",
			Example: map[string]any{"agreement": agreement, "bill": bill},
		},
	}
}
