package forms

import "tradehall/core"

func (*Forms) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "forms.forms",
			Title: "Intake forms",
			Body:  "Build a questionnaire once, such as a new client checklist, then send it to a client to fill in from their portal. Their answers land here and on the client's page.",
			Try:   "Open a form to see its questions, or start one from a template.",
			Href:  "/forms",
		},
	}
}

func (*Forms) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "forms.forms",
			Title: "Forms",
			Body:  "When we need details from you, such as information for a new setup, the form waits here for you to fill in.",
			Href:  "/portal/forms",
		},
	}
}
