package projects

import "tradehall/core"

func (*Projects) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "projects.projects",
			Title: "Projects",
			Body:  "Plan each job on a board of tasks and move them along as the work happens. Clients can follow the project and talk it through with you from their portal.",
			Try:   "Open a project and drag a task to the next column.",
			Href:  "/projects",
		},
	}
}

func (*Projects) PortalTour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "projects.projects",
			Title: "Projects",
			Body:  "Follow the work we're doing for you: what's done, what's next, and a place to talk any project through with us.",
			Href:  "/portal/projects",
		},
	}
}
