package support

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// CallOutcome is what became of a phone call to the support number.
type CallOutcome string

const (
	// CallInProgress is a call the attendant is still on.
	CallInProgress CallOutcome = ""
	// CallForwarded rang staff, and someone took it.
	CallForwarded CallOutcome = "forwarded"
	// CallTicket opened a ticket for a contact, or added to their open one.
	CallTicket CallOutcome = "ticket"
	// CallTriage is a request from a number no contact has, waiting for staff on the Calls page.
	CallTriage CallOutcome = "triage"
	// CallSpam was screened out as spam, a sales pitch, or a scam.
	CallSpam CallOutcome = "spam"
	// CallBlocked came from a blocked number and wasn't answered.
	CallBlocked CallOutcome = "blocked"
	// CallEnded needed nothing more, such as a question the attendant answered or a hang-up.
	CallEnded CallOutcome = "ended"
	// CallDismissed was waiting in triage until staff set it aside.
	CallDismissed CallOutcome = "dismissed"
	// CallOutgoing is a callback staff placed through the support number.
	CallOutgoing CallOutcome = "callback"
)

// PhoneCall is one call to or from the support number.
type PhoneCall struct {
	ID         int64                 `json:"id"`
	Direction  Direction             `json:"direction"`
	CallSID    *string               `json:"call_sid" db:"call_sid"`
	Phone      string                `json:"phone"`
	Verified   string                `json:"verified" db:",default"`
	CallerName string                `json:"caller_name" db:",default"`
	Business   string                `json:"business" db:",default"`
	Subject    string                `json:"subject" db:",default"`
	Summary    string                `json:"summary" db:",default"`
	Urgency    Priority              `json:"urgency" db:",default"`
	Transcript db.JSON[[]CallLine]   `json:"transcript"`
	Outcome    CallOutcome           `json:"outcome" db:",default"`
	Detail     string                `json:"detail" db:",default"`
	Status     string                `json:"status" db:",default"`
	Seconds    int                   `json:"seconds" db:",default"`
	Silences   int                   `json:"-" db:",default"`
	TicketID   *int64                `json:"ticket_id"`
	ContactID  *int64                `json:"contact_id"`
	UserID     *int64                `json:"user_id"`
	ResolvedAt *time.Time            `json:"resolved_at"`
	CreatedAt  time.Time             `json:"created_at"`
	UpdatedAt  time.Time             `json:"updated_at"`
	Contact    *models.ClientContact `json:"contact,omitzero" model:"belongs_to"`
	User       *models.User          `json:"user,omitzero" model:"belongs_to"`
}

// CallLine is one thing said on a call: by the caller, or by the attendant.
type CallLine struct {
	Who  string `json:"who"`
	Text string `json:"text"`
}

const (
	saidByCaller    = "caller"
	saidByAttendant = "attendant"
)

// BlockedNumber is a phone number whose calls are refused and whose texts are set aside.
type BlockedNumber struct {
	ID        int64     `json:"id"`
	Phone     string    `json:"phone"`
	Reason    string    `json:"reason" db:",default"`
	UserID    *int64    `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func createCallTables(ctx context.Context) error {
	err := schema.Create(ctx, "phone_calls", func(table *schema.Blueprint) {
		table.ID()
		table.String("direction")
		table.String("call_sid").Nullable().Unique()
		table.String("phone")
		table.String("verified").Default("")
		table.String("caller_name").Default("")
		table.String("business").Default("")
		table.String("subject").Default("")
		table.Text("summary").Default("")
		table.String("urgency").Default("")
		table.JSON("transcript").Default("[]")
		table.String("outcome").Default("")
		table.String("detail").Default("")
		table.String("status").Default("")
		table.Integer("seconds").Default(0)
		table.Integer("silences").Default(0)
		table.ForeignID("ticket_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("contact_id").Nullable().References("client_contacts").NullOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamp("resolved_at").Nullable()
		table.Timestamps()

		table.Index("phone", "created_at")
		table.Index("outcome", "resolved_at")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "blocked_numbers", func(table *schema.Blueprint) {
		table.ID()
		table.String("phone").Unique()
		table.String("reason").Default("")
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()
	})
}

// IsBlocked says whether calls and texts from the number are refused.
func IsBlocked(ctx context.Context, phone string) (bool, error) {
	return model.Query[BlockedNumber]().WhereEq("phone", phone).Exists(ctx)
}

// BlockNumber refuses the number's calls and sets aside its texts from now on. Calls and texts
// from it still waiting for staff are set aside too.
func BlockNumber(ctx context.Context, raw, reason string, by *models.User) (BlockedNumber, error) {
	phone, ok := models.PhoneNumber(raw)
	if !ok {
		return BlockedNumber{}, errors.New("that isn't a phone number")
	}
	var byID *int64
	if by != nil {
		byID = &by.ID
	}
	var block BlockedNumber
	err := db.Transaction(ctx, func(ctx context.Context) error {
		found, _, err := model.FirstOrCreate[BlockedNumber](ctx, db.Values{"phone": phone}, db.Values{"reason": truncate(strings.TrimSpace(reason), 255), "user_id": byID})
		if err != nil {
			return err
		}
		block = found
		now := date.Now(ctx)
		detail := "Blocked the number."
		if by != nil {
			detail = by.Name + " blocked the number."
		}
		if _, err := db.Table("phone_calls").WhereEq("phone", phone).WhereEq("outcome", CallTriage).WhereNull("resolved_at").
			Update(ctx, db.Values{"outcome": CallBlocked, "detail": detail, "resolved_at": now, "updated_at": now}); err != nil {
			return err
		}
		_, err = db.Table("text_messages").WhereEq("phone", phone).WhereEq("outcome", Triage).WhereNull("resolved_at").
			Update(ctx, db.Values{"outcome": Ignored, "detail": detail, "resolved_at": now, "media": "", "updated_at": now})
		if err != nil {
			return err
		}

		return errors.Join(event.Dispatch(ctx, CallsChanged{}), event.Dispatch(ctx, TextsChanged{}))
	})

	return block, err
}

// UnblockNumber lets the number call and text again.
func UnblockNumber(ctx context.Context, phone string) error {
	_, err := model.Query[BlockedNumber]().WhereEq("phone", phone).Delete(ctx)

	return err
}

// floodLimit is how many calls one number may make in floodWindow before the rest are refused
// unanswered, which stops an autodialer from running up the bill.
const (
	floodLimit  = 4
	floodWindow = 10 * time.Minute
)

func calledTooOften(ctx context.Context, phone string) (bool, error) {
	count, err := model.Query[PhoneCall]().WhereEq("phone", phone).WhereEq("direction", Incoming).
		WhereGe("created_at", date.Now(ctx).Add(-floodWindow)).Count(ctx)

	return count >= floodLimit, err
}

// callerOf finds who is calling from the number: the contact it belongs to, or nil when no
// contact has it or contacts at several clients share it. A caller ID the carrier marked as
// failing verification can be faked, so it matches nobody.
func callerOf(ctx context.Context, call *PhoneCall) (*models.ClientContact, error) {
	if verificationFailed(call.Verified) {
		return nil, nil
	}
	matches, err := contactsWithPhone(ctx, call.Phone)
	if err != nil || len(matches) == 0 || len(clientsOf(matches)) > 1 {
		return nil, err
	}

	return &matches[0], nil
}

// verificationFailed reads Twilio's StirVerstat: the carrier checked the caller ID's STIR/SHAKEN
// signature and it didn't hold up.
func verificationFailed(verstat string) bool {
	return strings.HasPrefix(verstat, "TN-Validation-Failed")
}

func (c *PhoneCall) say(who, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	c.Transcript.V = append(c.Transcript.V, CallLine{Who: who, Text: truncate(text, 2000)})
}

func (c *PhoneCall) callerSpoke() bool {
	for _, line := range c.Transcript.V {
		if line.Who == saidByCaller {
			return true
		}
	}
	return false
}

func (c *PhoneCall) turns() int {
	n := 0
	for _, line := range c.Transcript.V {
		if line.Who == saidByCaller {
			n++
		}
	}
	return n
}

// transcriptText is the call written out for a ticket or a note.
func (c *PhoneCall) transcriptText() string {
	var b strings.Builder
	for _, line := range c.Transcript.V {
		who := "Caller"
		if line.Who == saidByAttendant {
			who = "Attendant"
		}
		fmt.Fprintf(&b, "%s: %s\n", who, line.Text)
	}
	return strings.TrimSpace(b.String())
}

func (c *PhoneCall) save(ctx context.Context) error {
	c.UpdatedAt = date.Now(ctx)
	return model.Save(ctx, c)
}

// settleCall records what became of a call. Every outcome but triage needs nothing more from staff.
func settleCall(ctx context.Context, call *PhoneCall, outcome CallOutcome, detail string) error {
	call.Outcome, call.Detail = outcome, detail
	if outcome != CallTriage && call.ResolvedAt == nil {
		now := date.Now(ctx)
		call.ResolvedAt = &now
	}
	return call.save(ctx)
}

// callTicket puts what the caller said on a ticket for their contact: their open ticket from the
// past day when they call about it again, else a new one. It returns the ticket.
func callTicket(ctx context.Context, call *PhoneCall, contact *models.ClientContact, note string) (Ticket, error) {
	author, err := authorFor(ctx, contact)
	if err != nil {
		return Ticket{}, err
	}
	call.ContactID, call.UserID = &contact.ID, &author.ID

	body := callTicketBody(call, note)
	if call.TicketID != nil {
		ticket, err := model.Find[Ticket](ctx, *call.TicketID)
		if err == nil {
			_, err = Reply(ctx, &ticket, author, body, false)
		}
		return ticket, err
	}

	recent, err := model.Query[PhoneCall]().WhereEq("phone", call.Phone).WhereNotNull("ticket_id").WhereNe("id", call.ID).
		WhereGe("created_at", date.Now(ctx).Add(-24*time.Hour)).OrderByDesc("id").First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return Ticket{}, err
	}
	if err == nil {
		ticket, err := model.Find[Ticket](ctx, *recent.TicketID)
		if err == nil && ticket.Status != StatusClosed && ticket.ClientID == contact.ClientID {
			if _, err := Reply(ctx, &ticket, author, body, false); err != nil {
				return ticket, err
			}
			call.TicketID = &ticket.ID
			return ticket, nil
		}
		if err != nil && !db.IsNotFound(err) {
			return Ticket{}, err
		}
	}

	channel := contact.ReplyChannel
	if !channel.Valid() {
		channel = models.ReplyByEmail
	}
	subject := call.Subject
	if subject == "" {
		subject = "Phone call"
	}
	urgency := call.Urgency
	if !urgency.Valid() {
		urgency = Normal
	}
	ticket, err := openTicket(ctx, channel, contact.ClientID, author, truncate(subject, 120), body, urgency)
	if err != nil {
		return ticket, err
	}
	call.TicketID = &ticket.ID

	return ticket, nil
}

func callTicketBody(call *PhoneCall, note string) string {
	var b strings.Builder
	if note != "" {
		b.WriteString(note + "\n\n")
	}
	if call.Summary != "" {
		b.WriteString(call.Summary + "\n\n")
	}
	fmt.Fprintf(&b, "(By phone from %s.)", models.FormatPhone(call.Phone))
	if transcript := call.transcriptText(); transcript != "" {
		b.WriteString("\n\nWhat was said:\n" + transcript)
	}

	return b.String()
}

// AssignCall says who left a request from an unknown number. It saves the number on that contact,
// adding them to the client when they're new, and puts the request on a ticket.
func AssignCall(ctx context.Context, call PhoneCall, to TextAssignment, by *models.User) (models.ClientContact, Ticket, error) {
	contact, err := contactForAssignment(ctx, call.Phone, call.CallerName, to, by)
	if err != nil {
		return contact, Ticket{}, err
	}

	var ticket Ticket
	err = db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		if ticket, err = callTicket(ctx, &call, &contact, ""); err != nil {
			return err
		}
		return settleCall(ctx, &call, CallTicket, "Assigned by "+by.Name+".")
	})

	return contact, ticket, err
}

// DismissCall sets aside a request waiting in triage without a ticket.
func DismissCall(ctx context.Context, call PhoneCall, by *models.User) error {
	return settleCall(ctx, &call, CallDismissed, "Dismissed by "+by.Name+".")
}
