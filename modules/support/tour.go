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
