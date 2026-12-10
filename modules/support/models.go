package support

import (
	"html/template"
	"slices"
	"time"

	"tradehall/core/markdown"
	"tradehall/core/models"
)

type Status string

const (
	// StatusOpen tickets wait on staff.
	StatusOpen Status = "open"
	// StatusWaiting tickets wait on the client.
	StatusWaiting Status = "waiting"
	StatusClosed  Status = "closed"
)

type Priority string

const (
	Low    Priority = "low"
	Normal Priority = "normal"
	High   Priority = "high"
	Urgent Priority = "urgent"
)

func (p Priority) rank() int {
	switch p {
	case Low:
		return 0
	case High:
		return 2
	case Urgent:
		return 3
	default:
		return 1
	}
}

// Valid says whether p is one of the priorities.
func (p Priority) Valid() bool { return slices.Contains(priorities, p) }

var (
	statuses   = []Status{StatusOpen, StatusWaiting, StatusClosed}
	priorities = []Priority{Low, Normal, High, Urgent}
)

type Ticket struct {
	ID         int64    `json:"id"`
	ClientID   int64    `json:"client_id"`
	UserID     int64    `json:"user_id"`
	AssigneeID *int64   `json:"assignee_id"`
	Subject    string   `json:"subject"`
	Status     Status   `json:"status" db:",default"`
	Priority   Priority `json:"priority" db:",default"`
	// Channel is how replies reach the client. A ticket stays on the channel it came in on.
	Channel models.ReplyChannel `json:"channel" db:",default"`
	// ChannelRequest is a channel the client seemed to ask for in a longer message, waiting for
	// staff to confirm.
	ChannelRequest *models.ReplyChannel `json:"channel_request"`
	LastReplyAt    *time.Time           `json:"last_reply_at"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`

	Client   *models.Client `json:"client,omitzero" model:"belongs_to"`
	User     *models.User   `json:"user,omitzero" model:"belongs_to"`
	Assignee *models.User   `json:"assignee,omitzero" model:"belongs_to,foreign_key=assignee_id"`
}

type TicketReply struct {
	ID       int64  `json:"id"`
	TicketID int64  `json:"ticket_id"`
	UserID   int64  `json:"user_id"`
	Body     string `json:"body"`
	// BodyHTML is a staff member's or agent's Body rendered from Markdown. Clients write plain
	// text, often by email or text message, so theirs stays as written. It isn't stored.
	BodyHTML  template.HTML `json:"body_html,omitzero" db:"-"`
	Internal  bool          `json:"internal" db:",default"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`

	User        *models.User       `json:"user,omitzero" model:"belongs_to"`
	Attachments []TicketAttachment `json:"attachments,omitzero" model:"has_many"`
}

// rendered fills in BodyHTML for the replies staff wrote. Their users must be loaded.
func rendered(replies []TicketReply) []TicketReply {
	for i, reply := range replies {
		if reply.User != nil && reply.User.IsStaff() {
			replies[i].BodyHTML = markdown.Note(reply.Body)
		}
	}

	return replies
}

// TicketOpened is dispatched when anyone opens a ticket. Other modules may listen for it.
type TicketOpened struct {
	Ticket Ticket
	Author models.User
	Body   string
}

// TicketReplied is a reply both sides can see. Internal notes don't fire it.
type TicketReplied struct {
	Ticket Ticket
	Reply  TicketReply
	Author models.User
}
