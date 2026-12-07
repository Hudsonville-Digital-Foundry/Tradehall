package agents

import "tradehall/core"

func (*Agents) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "agents.agents",
			Title: "AI agents",
			Body:  "Agents are AI members of your staff, each with its own role. They can triage new tickets, draft replies, and catch up on back-office work, and you choose what waits for a person's approval.",
			Try:   "Open an agent to see its instructions and what it may do.",
			Href:  "/agents",
		},
	}
}
