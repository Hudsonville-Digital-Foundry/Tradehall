package support

import (
	"context"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/activity"
	"tradehall/core/models"
	"tradehall/core/signals"
)

// StaffUpdateMail tells staff a client opened a ticket or answered one.
type StaffUpdateMail struct {
	TicketID int64
	Subject  string
	Client   string
	Author   string
	Body     string
	Opened   bool
	URL      string
}

func (m StaffUpdateMail) Build() mail.Message {
	return mail.Message{Subject: fmt.Sprintf("[#%d] %s", m.TicketID, m.Subject), View: "support::mail.staff-update", Data: m}
}

// ClientReplyMail tells the client staff answered their ticket.
type ClientReplyMail struct {
	TicketID int64
	Subject  string
	Author   string
	Body     string
	URL      string
}

func (m ClientReplyMail) Build() mail.Message {
	return mail.Message{Subject: fmt.Sprintf("Re: %s [#%d]", m.Subject, m.TicketID), View: "support::mail.client-reply", Data: m}
}

func ticketPath(ticket Ticket) string {
	return fmt.Sprintf("/tickets/%d", ticket.ID)
}

func recordOpened(ctx context.Context, e TicketOpened) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Ticket.ClientID,
		UserID:          &e.Author.ID,
		Module:          "support",
		Description:     fmt.Sprintf("%s opened ticket #%d: %s", e.Author.Name, e.Ticket.ID, e.Ticket.Subject),
		URL:             ticketPath(e.Ticket),
		VisibleToClient: true,
	})

	return err
}

func emailStaffOnOpen(ctx context.Context, e TicketOpened) error {
	return emailStaff(ctx, e.Ticket, e.Author, e.Body, true)
}

func recordReply(ctx context.Context, e TicketReplied) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Ticket.ClientID,
		UserID:          &e.Author.ID,
		Module:          "support",
		Description:     fmt.Sprintf("%s replied to ticket #%d", e.Author.Name, e.Ticket.ID),
		URL:             ticketPath(e.Ticket),
		VisibleToClient: true,
	})

	return err
}

func emailOtherSide(ctx context.Context, e TicketReplied) error {
	if !e.Author.IsStaff() {
		return emailStaff(ctx, e.Ticket, e.Author, e.Reply.Body, false)
	}

	var recipients []mail.Recipient
	opener, err := model.Find[models.User](ctx, e.Ticket.UserID)
	switch {
	case err == nil && opener.BelongsToClient(e.Ticket.ClientID):
		recipients = []mail.Recipient{opener.MailAddress()}
	case err != nil && !db.IsNotFound(err):
		return err
	default:
		if recipients, err = models.Recipients(ctx, e.Ticket.ClientID); err != nil {
			return err
		}
	}
	if len(recipients) == 0 {
		return nil
	}

	return mail.To(recipients...).Queue(ctx, ClientReplyMail{
		TicketID: e.Ticket.ID,
		Subject:  e.Ticket.Subject,
		Author:   e.Author.Name,
		Body:     e.Reply.Body,
		URL:      urls.To(ctx, fmt.Sprintf("/portal/tickets/%d", e.Ticket.ID)),
	})
}

// emailStaff tells the assignee about client activity. Unassigned tickets go to
// SUPPORT_NOTIFY_ADDRESS.
func emailStaff(ctx context.Context, ticket Ticket, author models.User, body string, opened bool) error {
	var recipient mail.Recipient
	if ticket.AssigneeID != nil {
		assignee, err := model.Find[models.User](ctx, *ticket.AssigneeID)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			recipient = assignee.MailAddress()
		}
	}
	if address := laravel.ServicesOf[*Support](ctx).notifyAddress; recipient == nil && address != "" {
		recipient = mail.Addr(address)
	}
	if recipient == nil {
		return nil
	}

	client, err := model.Find[models.Client](ctx, ticket.ClientID)
	if err != nil {
		return err
	}

	return mail.To(recipient).Queue(ctx, StaffUpdateMail{
		TicketID: ticket.ID,
		Subject:  ticket.Subject,
		Client:   client.Name,
		Author:   author.Name,
		Body:     body,
		Opened:   opened,
		URL:      urls.To(ctx, ticketPath(ticket)),
	})
}

// signalOpened tells agents a client opened a ticket. Tickets staff or agents open don't signal,
// so an agent never triggers itself.
func signalOpened(ctx context.Context, e TicketOpened) error {
	if e.Author.IsStaff() {
		return nil
	}

	return signals.Send(ctx, "support.ticket_opened", &e.Ticket.ClientID,
		fmt.Sprintf("%s opened support ticket #%d (\"%s\", %s priority):\n\n%s",
			e.Author.Name, e.Ticket.ID, e.Ticket.Subject, titleCase(string(e.Ticket.Priority)), e.Body),
		map[string]any{"ticket_id": e.Ticket.ID, "client_id": e.Ticket.ClientID},
	)
}

func signalClientReply(ctx context.Context, e TicketReplied) error {
	if e.Author.IsStaff() {
		return nil
	}

	return signals.Send(ctx, "support.client_replied", &e.Ticket.ClientID,
		fmt.Sprintf("%s replied to support ticket #%d (\"%s\"):\n\n%s", e.Author.Name, e.Ticket.ID, e.Ticket.Subject, e.Reply.Body),
		map[string]any{"ticket_id": e.Ticket.ID, "client_id": e.Ticket.ClientID},
	)
}

func titleCase(word string) string {
	if word == "" {
		return word
	}

	return strings.ToUpper(word[:1]) + word[1:]
}
