package support

import (
	"context"

	"tradehall/core/catalog"
	"tradehall/core/models"
)

func (*Support) Events() []catalog.Kind {
	ticket := map[string]any{
		"id": 31, "client_id": 7, "subject": "Printer offline", "status": "open", "priority": "normal",
	}
	author := map[string]any{"id": 12, "name": "Dana Whitfield", "email": "dana@lakeshore.test", "staff": false}

	return []catalog.Kind{
		{
			Key:         "support.ticket_opened",
			Module:      "support",
			Label:       "Ticket opened",
			Description: "Anyone opened a support ticket. author.staff is false when a client opened it.",
			Example: map[string]any{
				"ticket": ticket, "author": author, "body": "The front desk printer says offline since this morning.",
			},
		},
		{
			Key:         "support.ticket_replied",
			Module:      "support",
			Label:       "Ticket replied to",
			Description: "Someone replied to a ticket where both sides can see it. Internal notes don't fire it.",
			Example: map[string]any{
				"ticket": ticket, "author": author,
				"reply": map[string]any{"id": 88, "body": "Still offline after a restart."},
			},
		},
		{
			Key:         "support.ticket_updated",
			Module:      "support",
			Label:       "Ticket status, priority, or assignee changed",
			Description: "Staff or an agent changed a ticket's status, priority, or assignee. changes holds only what changed, each with from and to.",
			Example: map[string]any{
				"ticket":  map[string]any{"id": 31, "client_id": 7, "subject": "Printer offline", "status": "closed", "priority": "normal", "assignee_id": 3},
				"changes": map[string]any{"status": map[string]any{"from": "open", "to": "closed"}},
			},
		},
	}
}

func authorOf(user models.User) map[string]any {
	return map[string]any{"id": user.ID, "name": user.Name, "email": user.Email, "staff": user.IsStaff()}
}

func publishOpened(ctx context.Context, e TicketOpened) error {
	return catalog.Publish(ctx, "support.ticket_opened", &e.Ticket.ClientID, map[string]any{
		"ticket": e.Ticket, "author": authorOf(e.Author), "body": e.Body,
	})
}

func publishReplied(ctx context.Context, e TicketReplied) error {
	return catalog.Publish(ctx, "support.ticket_replied", &e.Ticket.ClientID, map[string]any{
		"ticket": e.Ticket, "author": authorOf(e.Author),
		"reply": map[string]any{"id": e.Reply.ID, "body": e.Reply.Body},
	})
}
