package support

import (
	"context"
	"fmt"
	"html/template"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/activity"
	"tradehall/core/mailers"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/core/signals"
)

// StaffUpdateMail tells staff a client opened a ticket or answered one.
// TrackedReply is what emailed staff replies are filed under, for open and click tracking.
const TrackedReply = "ticket_reply"

type StaffUpdateMail struct {
	TicketID int64
	Subject  string
	Client   string
	Author   string
	Body     string
	Opened   bool
	URL      string
	replyable
}

func (m StaffUpdateMail) Build() mail.Message {
	return m.message(fmt.Sprintf("[#%d] %s", m.TicketID, m.Subject), "support::mail.staff-update", m)
}

func (m StaffUpdateMail) replyVia(address string) mail.Mailable {
	m.ReplyTo = address
	return m
}

// ClientReplyMail tells the client staff answered their ticket.
type ClientReplyMail struct {
	TicketID int64
	ReplyID  int64
	Subject  string
	Author   string
	Body     string
	URL      string
	replyable
}

// BodyHTML is the reply rendered from Markdown for the email.
func (m ClientReplyMail) BodyHTML() template.HTML {
	return markdown.Note(m.Body)
}

func (m ClientReplyMail) Build() mail.Message {
	message := m.message(fmt.Sprintf("Re: %s [#%d]", m.Subject, m.TicketID), "support::mail.client-reply", m)
	if m.ReplyID == 0 {
		return message
	}

	return mailers.Track(message, TrackedReply, m.ReplyID)
}

func (m ClientReplyMail) replyVia(address string) mail.Mailable {
	m.ReplyTo = address
	return m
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

func emailStaffOnReply(ctx context.Context, e TicketReplied) error {
	if e.Author.IsStaff() {
		return nil
	}

	return emailStaff(ctx, e.Ticket, e.Author, e.Reply.Body, false)
}

func portalURL(ctx context.Context, ticket Ticket) string {
	return urls.To(ctx, fmt.Sprintf("/portal/tickets/%d", ticket.ID))
}

// emailStaff tells the assignee about client activity. Unassigned tickets go to
// SUPPORT_NOTIFY_ADDRESS.
func emailStaff(ctx context.Context, ticket Ticket, author models.User, body string, opened bool) error {
	var (
		recipient mail.Recipient
		userID    int64
	)
	if ticket.AssigneeID != nil {
		assignee, err := model.Find[models.User](ctx, *ticket.AssigneeID)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil && !assignee.IsServiceAccount() {
			recipient, userID = assignee.MailAddress(), assignee.ID
		}
	}
	if address := laravel.ServicesOf[*Support](ctx).notifyAddress; recipient == nil && address != "" {
		recipient = mail.Addr(address)
		// When the notify address is a staff member's, they can answer the email too.
		if staff, err := senderOf(ctx, address); err != nil {
			return err
		} else if staff != nil && staff.IsStaff() {
			userID = staff.ID
		}
	}
	if recipient == nil {
		return nil
	}

	client, err := model.Find[models.Client](ctx, ticket.ClientID)
	if err != nil {
		return err
	}

	return send(ctx, ticket.ID, userID, recipient, StaffUpdateMail{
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
