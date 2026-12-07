package proposals

import "tradehall/core"

func (*Proposals) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "proposals.proposals",
			Title: "Proposals",
			Body:  "Lay out the scope and price of a job and send it. The client reads and accepts it from their portal, and you see the moment they do.",
			Try:   "Open a proposal to see what the client sees.",
			Href:  "/proposals",
		},
	}
}

func (*Proposals) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "proposals.proposals",
			Title: "Proposals",
			Body:  "Read the proposals we send you and accept them online when you're ready.",
			Href:  "/portal/proposals",
		},
	}
}
