package chat

import "tradehall/core"

func (*Chat) Tour() []core.TourStep {
	return []core.TourStep{
		{
			Key:   "chat.chat",
			Title: "Chat",
			Body:  "Talk with your team and your AI agents in threads. When an agent needs a person to approve something, it asks in its thread and you answer right there.",
			Try:   "Open a thread and reply.",
			Href:  "/chat",
		},
	}
}
