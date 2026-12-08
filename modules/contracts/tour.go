package contracts

import "tradehall/core"

func (*Contracts) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "contracts.contracts",
			Title: "Contracts",
			Body:  "Write contracts from your templates and have clients sign them online. Every signed contract keeps a record of who signed and when.",
			Try:   "Open a signed contract and look at its signing record.",
			Href:  "/contracts",
		},
	}
}

func (*Contracts) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "contracts.contracts",
			Title: "Contracts",
			Body:  "Read and sign our contracts online. Signed copies stay here for you.",
			Href:  "/portal/contracts",
		},
	}
}
