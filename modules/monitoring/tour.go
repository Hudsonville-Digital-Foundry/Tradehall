package monitoring

import "tradehall/core"

func (*Monitoring) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "monitoring.monitoring",
			Title: "Monitoring",
			Body:  "Background jobs, scheduled tasks, and agent and automation runs, with alerts when something fails.",
			Href:  "/monitoring",
		},
	}
}
