package stripe

import "tradehall/core"

func (*Stripe) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "stripe.billing",
			Title: "Billing",
			Body:  "Save a card or bank account, pay invoices online, and turn on automatic payments if you like.",
			Href:  "/portal/billing",
		},
	}
}
