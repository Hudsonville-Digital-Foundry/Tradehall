package support

import "tradehall/core"

func (*Support) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "support.tickets",
			Title: "Support tickets",
			Body:  "Clients open tickets from their portal, and you answer them here. Each ticket keeps the whole conversation, internal notes only staff see, attachments, priority, and status.",
			Try:   "Open a ticket and leave an internal note.",
			Href:  "/tickets",
		},
		{
			Key:   "support.texts",
			Title: "Texts",
			Body:  "Clients can text your Twilio number, and each text lands on a ticket. Texts from numbers no contact has wait here until you say who sent them.",
			Try:   "Put a mobile phone on a client contact so their texts find them.",
			Href:  "/support/texts",
		},
	}
}

func (*Support) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "support.support",
			Title: "Support",
			Body:  "Ask us for help here. Open a request, attach a screenshot, and follow our replies until it's sorted.",
			Try:   "Open a request to see how it works.",
			Href:  "/portal/tickets",
		},
	}
}
