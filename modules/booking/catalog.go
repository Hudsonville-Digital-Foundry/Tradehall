package booking

import "tradehall/core/catalog"

func catalogKinds() []catalog.Kind {
	appointment := map[string]any{
		"id": 4, "service_id": 1, "lead_id": 12, "name": "Dana Whitfield", "company": "Lakeshore Insurance Group",
		"email": "dana@lakeshore.example", "phone": "616-555-0142", "notes": "Our insurer wants MFA by March.",
		"starts_at": "2026-12-11T14:00:00Z", "ends_at": "2026-12-11T16:00:00Z", "status": "booked",
	}
	service := map[string]any{"id": 1, "name": "Tech Checkup", "slug": "tech-checkup", "minutes": 120}

	return []catalog.Kind{
		{
			Key: "booking.appointment_booked", Module: "booking", Label: "Time booked",
			Description: "Someone booked time on the public booking page. lead_id is the lead it was filed under.",
			Example:     map[string]any{"appointment": appointment, "service": service},
		},
		{
			Key: "booking.appointment_moved", Module: "booking", Label: "Booking moved",
			Description: "The person who booked moved their booking to another time.",
			Example:     map[string]any{"appointment": appointment, "service": service},
		},
		{
			Key: "booking.appointment_cancelled", Module: "booking", Label: "Booking cancelled",
			Description: "A booking was cancelled, by the person who booked it or by staff (by_staff).",
			Example:     map[string]any{"appointment": appointment, "service": service, "by_staff": false},
		},
	}
}
