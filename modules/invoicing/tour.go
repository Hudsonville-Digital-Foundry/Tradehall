package invoicing

import "tradehall/core"

func (*Invoicing) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "invoicing.quotes",
			Title: "Quotes",
			Body:  "Price a job line by line and send it. The client accepts the quote from their portal.",
			Href:  "/quotes",
		},
		{
			Key:   "invoicing.invoices",
			Title: "Invoices",
			Body:  "Bill one-off work, or set an invoice to repeat every month. Record checks, cash, and bank transfers, including partial payments, and see what each client owes.",
			Try:   "Open an unpaid invoice and look at Record payment.",
			Href:  "/invoices",
		},
	}
}

func (*Invoicing) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "invoicing.quotes",
			Title: "Quotes",
			Body:  "Review the price of upcoming work and accept it online.",
			Href:  "/portal/quotes",
		},
		{
			Key:   "invoicing.invoices",
			Title: "Invoices",
			Body:  "Every invoice we've sent you, what's paid, and what's still due.",
			Href:  "/portal/invoices",
		},
	}
}
