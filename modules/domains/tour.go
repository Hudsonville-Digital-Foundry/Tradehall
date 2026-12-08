package domains

import "tradehall/core"

func (*Domains) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "domains.domains",
			Title: "Domains",
			Body:  "Your clients' domains, synced from Cloudflare, with the client each belongs to and when it renews, so renewals get billed before they lapse.",
			Try:   "Open a domain to see its renewal and DNS details.",
			Href:  "/domains",
		},
	}
}

func (*Domains) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "domains.domains",
			Title: "Domains",
			Body:  "The domains we look after for you and when each one renews.",
			Href:  "/portal/domains",
		},
	}
}
