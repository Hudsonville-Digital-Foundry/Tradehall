package support

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// OpenTicket opens a ticket from either side of the counter, with its first message.
func OpenTicket(ctx context.Context, clientID int64, author *models.User, subject, body string, priority Priority, attachments ...NewAttachment) (Ticket, error) {
	ticket := Ticket{ClientID: clientID, UserID: author.ID, Subject: subject, Priority: priority}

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
