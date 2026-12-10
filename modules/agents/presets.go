package agents

// Preset is a starting point offered when creating an agent. Everything in it can be changed after.
type Preset struct {
	Key          string      `json:"key"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Instructions string      `json:"instructions"`
	Tools        []AgentTool `json:"tools"`
	Signals      []string    `json:"signals"`
	Intake       bool        `json:"intake"`
	Personality  Personality `json:"personality"`
}

func Presets() []Preset {
	return []Preset{
		{
			Key:  "support",
			Name: "Support triage",
			Description: "Reads each new ticket and client reply, sets priority, leaves an internal note, and " +
				"drafts a reply for a person to approve.",
			Instructions: `When a client opens a ticket or replies to one:
1. Read the ticket and the client's recent activity, open invoices, and projects. Look at any screenshots or files attached to the ticket.
2. Set the priority: urgent if the business can't work (email, internet, or payments down), high if one person can't work, normal otherwise.
3. Leave an internal note with the likely cause, what to check first, and anything relevant from the client's history.
4. Draft a short, friendly reply to the client that acknowledges the problem and gives one clear next step. Never promise a time you can't see in the records.
Don't close tickets.`,
			Tools: []AgentTool{
				{Name: "support_get_ticket"},
				{Name: "support_get_attachment"},
				{Name: "support_list_tickets"},
				{Name: "clients_get"},
				{Name: "invoicing_list_invoices"},
				{Name: "projects_list"},
				{Name: "support_update_ticket"},
				{Name: "support_reply", Approval: true},
			},
			Signals:     []string{"support.ticket_opened", "support.client_replied"},
			Personality: Personality{Tone: "friendly", Length: "balanced"},
		},
		{
			Key:  "intake",
			Name: "Website intake",
			Description: "Takes requests from the public intake form, matches or adds the client, and opens a " +
				"ticket with a clean summary.",
			Instructions: `Each run is one inquiry from the website form.
1. Search for an existing client by the email domain, business name, and phone number.
2. If none matches, add the client with the details given.
3. Open a ticket for the client. Write a clear subject, restate the request in plain language, and list the contact's name, email, and phone so staff can reach them.
4. Use urgent priority only for an outage that stops the business from working.
If the message is spam or not a request for service, do nothing and say so in your summary.`,
			Tools: []AgentTool{
				{Name: "clients_search"},
				{Name: "clients_get"},
				{Name: "clients_create"},
				{Name: "support_open_ticket"},
			},
			Signals:     []string{},
			Intake:      true,
			Personality: Personality{Tone: "professional", Length: "brief"},
		},
		{
			Key:  "assistant",
			Name: "Back-office assistant",
			Description: "Run by hand for jobs like summarizing what's overdue or catching up on tickets. Any " +
				"change waits for approval.",
			Instructions: "Help the staff with whatever they ask. Read as much as you need. Anything that changes " +
				"records or emails a client needs approval, so explain each queued action clearly.",
			Tools: []AgentTool{
				{Name: "clients_search"},
				{Name: "clients_get"},
				{Name: "invoicing_list_invoices"},
				{Name: "invoicing_get_invoice"},
				{Name: "invoicing_summary"},
				{Name: "support_list_tickets"},
				{Name: "support_get_ticket"},
				{Name: "support_get_attachment"},
				{Name: "projects_list"},
				{Name: "projects_get"},
				{Name: "support_reply", Approval: true},
				{Name: "support_update_ticket", Approval: true},
				{Name: "projects_add_task", Approval: true},
				{Name: "projects_move_task", Approval: true},
				{Name: "invoicing_create_invoice", Approval: true},
			},
			Signals:     []string{},
			Personality: Personality{Tone: "direct", Length: "brief"},
		},
	}
}
