package automations

import "tradehall/core"

func (*Automations) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "automations.automations",
			Title: "Automations",
			Body:  "Run a small script when something happens, such as a ticket opening or an invoice being paid, or on a schedule. Describe what you want and Tradehall drafts the script for you to review.",
			Try:   "Open an automation and look at its test runs.",
			Href:  "/automations",
		},
	}
}
