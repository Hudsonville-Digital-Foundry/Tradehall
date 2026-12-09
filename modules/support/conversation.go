package support

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"tradehall/core/catalog"
	"tradehall/core/models"
)

// OpenTicket opens a ticket from either side of the counter, with its first message. Replies go
// out the way the client prefers.
func OpenTicket(ctx context.Context, clientID int64, author *models.User, subject, body string, priority Priority, attachments ...NewAttachment) (Ticket, error) {
	channel, err := preferredChannel(ctx, clientID, author)
	if err != nil {
		return Ticket{}, err
	}

	return openTicket(ctx, channel, clientID, author, subject, body, priority, attachments...)
}

// openTicket opens a ticket whose replies go out on channel, such as one that came in by text.
func openTicket(ctx context.Context, channel models.ReplyChannel, clientID int64, author *models.User, subject, body string, priority Priority, attachments ...NewAttachment) (Ticket, error) {
	ticket := Ticket{ClientID: clientID, UserID: author.ID, Subject: subject, Priority: priority, Channel: channel}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &ticket); err != nil {
			return err
		}
		if _, err := addReply(ctx, &ticket, author, body, false, attachments); err != nil {
			return err
		}

		return event.Dispatch(ctx, TicketOpened{Ticket: ticket, Author: *author, Body: body})
	})

	return ticket, err
}

// Reply adds a reply and moves the ticket to whoever needs to act next. Internal notes stay with
// staff and leave the status alone. Attachments go to the uploads disk (core/files).
func Reply(ctx context.Context, ticket *Ticket, author *models.User, body string, internal bool, attachments ...NewAttachment) (TicketReply, error) {
	reply, err := addReply(ctx, ticket, author, body, internal, attachments)
	if err != nil || reply.Internal {
		return reply, err
	}

	return reply, event.Dispatch(ctx, TicketReplied{Ticket: *ticket, Reply: reply, Author: *author})
}

func addReply(ctx context.Context, ticket *Ticket, author *models.User, body string, internal bool, attachments []NewAttachment) (TicketReply, error) {
	reply := TicketReply{TicketID: ticket.ID, UserID: author.ID, Body: body, Internal: internal && author.IsStaff()}
	if err := model.Create(ctx, &reply); err != nil {
		return reply, err
	}
	stored, err := attach(ctx, reply, attachments)
	if err != nil {
		return reply, err
	}
	reply.Attachments = stored

	if !reply.Internal {
		status := StatusOpen
		if author.IsStaff() {
			status = StatusWaiting
		}

		if err := model.Update(ctx, ticket, db.Values{"status": status, "last_reply_at": date.Now(ctx)}); err != nil {
			return reply, err
		}
	}

	return reply, nil
}

// Change sets a ticket's status, priority, assignee, or channel, and announces what changed as the
// support.ticket_updated event, so automations can act on a ticket being closed or reassigned.
func Change(ctx context.Context, ticket *Ticket, values db.Values) error {
	if len(values) == 0 {
		return nil
	}
	before := *ticket
	if err := model.Update(ctx, ticket, values); err != nil {
		return err
	}

	changes := map[string]any{}
	if before.Status != ticket.Status {
		changes["status"] = map[string]any{"from": before.Status, "to": ticket.Status}
	}
	if before.Priority != ticket.Priority {
		changes["priority"] = map[string]any{"from": before.Priority, "to": ticket.Priority}
	}
	if before.Channel != ticket.Channel {
		changes["channel"] = map[string]any{"from": before.Channel, "to": ticket.Channel}
	}
	if !sameID(before.AssigneeID, ticket.AssigneeID) {
		changes["assignee_id"] = map[string]any{"from": before.AssigneeID, "to": ticket.AssigneeID}
	}
	if len(changes) == 0 {
		return nil
	}

	return catalog.Publish(ctx, "support.ticket_updated", &ticket.ClientID, map[string]any{
		"ticket": ticket, "changes": changes,
	})
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}
