package support

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/activity"
	"tradehall/core/branding"
	"tradehall/core/deliveries"
	"tradehall/core/models"
)

// addTicketChannels gives tickets the channel their replies go out on. Tickets someone texted
// in before this stay on text; the rest are email, which is what they got.
func addTicketChannels(ctx context.Context) error {
	err := schema.Alter(ctx, "tickets", func(table *schema.Blueprint) {
		table.String("channel").Default(string(models.ReplyByEmail))
		table.String("channel_request").Nullable()
	})
	if err != nil {
		return err
	}

	texted, err := db.Table("text_messages").
		WhereEq("direction", Incoming).
		WhereIn("outcome", []Outcome{Opened, Replied}).
		WhereNotNull("ticket_id").
		Pluck[int64](ctx, "ticket_id")
	if err != nil || len(texted) == 0 {
		return err
	}
	_, err = db.Table("tickets").WhereIn("id", texted).Update(ctx, db.Values{"channel": models.ReplyByText})

	return err
}

// Reach is who a staff reply on a ticket goes to, and how. Channel can differ from the ticket's
// when nobody can be reached on that one, such as after a STOP or a hard bounce; Note says why.
type Reach struct {
	Channel models.ReplyChannel `json:"channel"`
	Emails  []EmailRecipient    `json:"emails"`
	Texts   []TextRecipient     `json:"texts"`
	Note    string              `json:"note"`

	// fallback is the client's own address, for a client with no contacts to email.
	fallback []mail.Recipient
}

// EmailRecipient is someone a staff reply will be emailed to. UserID gives them a reply address
// that threads their answer back onto the ticket.
type EmailRecipient struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	UserID  int64  `json:"-"`
}

// Nobody is true when a reply would reach no one.
func (r Reach) Nobody() bool {
	return len(r.Emails) == 0 && len(r.Texts) == 0 && len(r.fallback) == 0
}

// reachFor works out where a staff reply on the ticket goes.
func reachFor(ctx context.Context, ticket Ticket) (Reach, error) {
	people, err := ticketPeople(ctx, ticket)
	if err != nil {
		return Reach{}, err
	}
	emails, emailNote, err := emailRecipients(ctx, people)
	if err != nil {
		return Reach{}, err
	}
	texts, textNote, err := textTargets(ctx, ticket, people)
	if err != nil {
		return Reach{}, err
	}
	usable := slices.DeleteFunc(slices.Clone(texts), func(r TextRecipient) bool { return r.OptedOut })

	reach := Reach{Channel: ticket.Channel}
	switch {
	case ticket.Channel == models.ReplyByText && len(usable) > 0:
		reach.Texts = usable
	case ticket.Channel == models.ReplyByText && len(emails) > 0:
		reach.Channel, reach.Emails = models.ReplyByEmail, emails
		reach.Note = textNote + " Replies are emailed instead."
	case ticket.Channel == models.ReplyByText:
		reach.Note = textNote + " Nobody on the ticket has an email address either, so replies reach no one."
	case len(emails) > 0:
		reach.Emails = emails
	case len(people) == 0:
		// A client with no contacts hears at its own address, which can't reply by email.
		reach.fallback, err = models.Recipients(ctx, ticket.ClientID)
		if err != nil {
			return reach, err
		}
		for _, r := range reach.fallback {
			if address, ok := r.(mail.Address); ok {
				reach.Emails = append(reach.Emails, EmailRecipient{Name: address.Name, Address: address.Email})
			}
		}
	case len(usable) > 0:
		reach.Channel, reach.Texts = models.ReplyByText, usable
		reach.Note = emailNote + " Replies are texted instead."
	default:
		reach.Note = emailNote + " " + textNote + " Replies reach no one."
	}

	return reach, nil
}

// ticketPeople are the client's people a ticket's replies are for: whoever opened it, or for a
// ticket staff opened, the client's contacts.
func ticketPeople(ctx context.Context, ticket Ticket) ([]models.ClientContact, error) {
	opener, err := model.Find[models.User](ctx, ticket.UserID)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	if err == nil && opener.BelongsToClient(ticket.ClientID) {
		contact, err := model.Query[models.ClientContact]().WhereEq("user_id", opener.ID).First(ctx)
		if db.IsNotFound(err) {
			email := opener.Email
			return []models.ClientContact{{ClientID: ticket.ClientID, UserID: &opener.ID, Name: opener.Name, Email: &email, ReplyChannel: models.ReplyByEmail, User: &opener}}, nil
		}
		if err != nil {
			return nil, err
		}
		contact.User = &opener

		return []models.ClientContact{contact}, nil
	}

	return models.ContactsOf(ctx, ticket.ClientID)
}

// emailRecipients are the people who can be emailed: a portal login's own address, else the
// contact's. Addresses that unsubscribed, hard-bounced, or reported spam are left out.
func emailRecipients(ctx context.Context, people []models.ClientContact) ([]EmailRecipient, string, error) {
	var found []EmailRecipient
	for _, person := range people {
		switch {
		case person.User != nil && person.User.IsActive() && !person.User.IsServiceAccount():
			found = append(found, EmailRecipient{Name: person.User.Name, Address: person.User.Email, UserID: person.User.ID})
		case person.Email != nil && *person.Email != "" && !strings.HasSuffix(*person.Email, ".invalid"):
			recipient := EmailRecipient{Name: person.Name, Address: *person.Email}
			if person.UserID != nil {
				recipient.UserID = *person.UserID
			}
			found = append(found, recipient)
		}
	}
	if len(found) == 0 {
		return nil, "Nobody on the ticket has an email address.", nil
	}

	addresses := make([]string, len(found))
	for i, r := range found {
		addresses[i] = r.Address
	}
	standing, err := deliveries.For(ctx, deliveries.Email, addresses...)
	if err != nil {
		return nil, "", err
	}
	kept := slices.DeleteFunc(slices.Clone(found), func(r EmailRecipient) bool {
		status, known := standing[r.Address]
		return known && !status.Subscribed
	})
	if len(kept) == 0 {
		reason := "can't take email"
		if status := standing[found[0].Address]; status.Reason != nil {
			reason = *status.Reason
		}
		return nil, fmt.Sprintf("%s %s.", found[0].Address, reason), nil
	}

	return kept, "", nil
}

// textTargets are the numbers a text reply would go to: those that texted the ticket, else the
// mobiles of its people (for a ticket staff opened, just the first, preferring the primary
// contact, so one reply doesn't text the whole office). OptedOut marks numbers that replied STOP.
func textTargets(ctx context.Context, ticket Ticket, people []models.ClientContact) ([]TextRecipient, string, error) {
	texted, err := textRecipients(ctx, ticket.ID)
	if err != nil {
		return nil, "", err
	}
	targets := texted
	if len(targets) == 0 {
		for _, person := range people {
			phone, ok := person.Mobile()
			if !ok {
				continue
			}
			out, err := optedOut(ctx, phone)
			if err != nil {
				return nil, "", err
			}
			targets = append(targets, TextRecipient{Name: person.Name, Phone: phone, OptedOut: out, Formatted: models.FormatPhone(phone)})
			if len(people) > 1 {
				break
			}
		}
	}
	if len(targets) == 0 {
		return nil, "Nobody on the ticket has a mobile number.", nil
	}

	ready, err := servicesOf(ctx).CanText(ctx)
	if err != nil {
		return nil, "", err
	}
	if !ready {
		for i := range targets {
			targets[i].OptedOut = true
		}
		return targets, "Twilio isn't connected, so nothing can be texted.", nil
	}
	if !slices.ContainsFunc(targets, func(r TextRecipient) bool { return !r.OptedOut }) {
		return targets, fmt.Sprintf("%s replied STOP.", targets[0].Formatted), nil
	}

	return targets, "", nil
}

// ChannelProblem is why a ticket can't switch to a channel.
type ChannelProblem struct {
	Message string
}

func (p *ChannelProblem) Error() string { return p.Message }

// SetChannel moves a ticket's replies to email or text and clears any request waiting for staff
// to confirm. It refuses a channel nobody on the ticket can be reached on.
func SetChannel(ctx context.Context, ticket *Ticket, channel models.ReplyChannel, by *models.User) error {
	if !channel.Valid() {
		return &ChannelProblem{"Choose email or text."}
	}
	if channel != ticket.Channel {
		trial := *ticket
		trial.Channel = channel
		reach, err := reachFor(ctx, trial)
		if err != nil {
			return err
		}
		if reach.Channel != channel {
			note, _, _ := strings.Cut(reach.Note, " Replies")
			return &ChannelProblem{note}
		}
	}

	changed := channel != ticket.Channel
	if err := Change(ctx, ticket, db.Values{"channel": channel, "channel_request": nil}); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        ticket.ClientID,
		UserID:          &by.ID,
		Module:          "support",
		Description:     fmt.Sprintf("%s moved ticket #%d to %s", by.Name, ticket.ID, channelWords(channel)),
		URL:             ticketPath(*ticket),
		VisibleToClient: true,
	})

	return err
}

func channelWords(channel models.ReplyChannel) string {
	if channel == models.ReplyByText {
		return "text messages"
	}
	return "email"
}

// preferredChannel is the channel a new ticket starts on when it didn't come in by text or email:
// the opener's own preference, or for a ticket staff open, the primary contact's.
func preferredChannel(ctx context.Context, clientID int64, author *models.User) (models.ReplyChannel, error) {
	query := model.Query[models.ClientContact]()
	if author.IsStaff() {
		query = query.WhereEq("client_id", clientID).WhereEq("is_primary", true)
	} else {
		query = query.WhereEq("user_id", author.ID)
	}
	contact, err := query.First(ctx)
	if db.IsNotFound(err) {
		return models.ReplyByEmail, nil
	}
	if err != nil {
		return "", err
	}
	if contact.ReplyChannel == models.ReplyByText && contact.HasMobile() {
		return models.ReplyByText, nil
	}

	return models.ReplyByEmail, nil
}

var (
	emailWord = `(?:e-?mail(?:ing)?)`
	textWord  = `(?:text(?:ing)?|txt|sms|text messages?)`

	// A whole message that only asks to switch, give or take a please, switches without staff.
	switchOnly = `^(?:(?:ok(?:ay)?|hi|hey|sorry|actually|also),? )*(?:(?:please|pls|can you|could you|can we|could we|would you|you can|feel free to|go ahead and|i'?d like (?:you )?to|just) )*` +
		`(?:%[1]s me|(?:switch|move|change|go|send (?:it|them|replies|updates)|keep (?:it|this))(?: this| it| this ticket| me| us| over)* to %[1]s|` +
		`(?:reply|respond|answer|contact me|reach me|send (?:it|replies|updates)|keep (?:it|this)) (?:by|via|over|on) %[1]s|` +
		`%[1]s (?:is|works) better(?: for me)?|(?:i )?prefer %[1]s|%[1]s(?: me)? instead)` +
		`(?: (?:instead|please|pls|thanks|thank you|from now on|going forward|for this|for this one|if that'?s ok(?:ay)?))*$`
	emailOnly = regexp.MustCompile(fmt.Sprintf(switchOnly, emailWord))
	textOnly  = regexp.MustCompile(fmt.Sprintf(switchOnly, textWord))

	// Inside a longer message, the same words need staff to confirm.
	mentions    = `\b(?:%[1]s me\b|(?:by|via|over|to|prefer) %[1]s\b|%[1]s (?:instead|is better|works better))`
	emailAsked  = regexp.MustCompile(fmt.Sprintf(mentions, emailWord))
	textAsked   = regexp.MustCompile(fmt.Sprintf(mentions, textWord))
	emailRefuse = regexp.MustCompile(`\b(?:don'?t|do not|no more|stop) (?:` + emailWord + `)`)
	textRefuse  = regexp.MustCompile(`\b(?:don'?t|do not|no more|stop) (?:` + textWord + `)`)
	// "Email me the invoice" asks for a file, and "text me when you're here" for a heads-up.
	sendMeSomething = regexp.MustCompile(`\b(?:e-?mail|text|txt) me (?:the|a|an|it|that|those|them|this|your|my|copies|copy|when|if|once|before|at|back)\b`)
	ticketTag       = regexp.MustCompile(`#\d+\b`)
)

// AskedChannel reads a client's message for a request to hear back another way. sure is true when
// the message does nothing else, so the ticket can switch without staff.
func AskedChannel(body string) (channel models.ReplyChannel, sure, found bool) {
	text := strings.ToLower(strings.TrimSpace(body))
	text = strings.Join(strings.Fields(ticketTag.ReplaceAllString(text, "")), " ")
	text = strings.NewReplacer("’", "'", "e mail", "email").Replace(text)
	short := strings.Trim(strings.ReplaceAll(text, ",", ""), " .!?:;-")

	switch {
	case emailOnly.MatchString(short):
		return models.ReplyByEmail, true, true
	case textOnly.MatchString(short):
		return models.ReplyByText, true, true
	}

	plain := sendMeSomething.ReplaceAllString(text, "")
	noTexts, noEmail := textRefuse.MatchString(plain), emailRefuse.MatchString(plain)
	plain = emailRefuse.ReplaceAllString(textRefuse.ReplaceAllString(plain, ""), "")
	wantsEmail := emailAsked.MatchString(plain) || noTexts
	wantsText := textAsked.MatchString(plain) || noEmail
	switch {
	case wantsEmail && !wantsText:
		return models.ReplyByEmail, false, true
	case wantsText && !wantsEmail:
		return models.ReplyByText, false, true
	}

	return "", false, false
}

// noticeChannelAsk is the listener for client messages: a plain "email me instead" by text, or
// "text me" by email, moves the ticket; a request inside a longer message waits for staff.
func noticeChannelAsk(ctx context.Context, ticket Ticket, author models.User, body string, opening bool) error {
	if author.IsStaff() {
		return nil
	}
	want, sure, found := AskedChannel(body)
	if !found || want == ticket.Channel {
		return nil
	}

	if sure {
		err := SetChannel(ctx, &ticket, want, &author)
		if _, refused := err.(*ChannelProblem); !refused {
			if err != nil || opening {
				return err
			}
			return confirmChannel(ctx, ticket)
		}
	}

	if _, err := db.Table("tickets").WhereEq("id", ticket.ID).Update(ctx, db.Values{"channel_request": want}); err != nil {
		return err
	}

	return event.Dispatch(ctx, TicketChanged{TicketID: ticket.ID, ClientID: ticket.ClientID, Internal: true})
}

func noticeAskOnOpen(ctx context.Context, e TicketOpened) error {
	return noticeChannelAsk(ctx, e.Ticket, e.Author, e.Body, true)
}

func noticeAskOnReply(ctx context.Context, e TicketReplied) error {
	return noticeChannelAsk(ctx, e.Ticket, e.Author, e.Reply.Body, false)
}

// confirmChannel tells the client, by text either way, that their switch took. Moving to email
// is confirmed on the phone they asked from; moving to text, on the phone that will get replies.
func confirmChannel(ctx context.Context, ticket Ticket) error {
	reach, err := reachFor(ctx, ticket)
	if err != nil {
		return err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}

	if ticket.Channel == models.ReplyByEmail {
		texted, err := textRecipients(ctx, ticket.ID)
		if err != nil || len(texted) == 0 || len(reach.Emails) == 0 {
			return err
		}
		body := fmt.Sprintf("%s: Got it. We'll email replies about ticket #%d to %s.", brand.Name, ticket.ID, reach.Emails[0].Address)
		for _, r := range texted {
			if !r.OptedOut {
				if err := queueText(ctx, r.Phone, &ticket.ID, nil, body); err != nil {
					return err
				}
			}
		}
		return nil
	}

	for _, r := range reach.Texts {
		body := fmt.Sprintf("%s: Got it. We'll text replies about ticket #%d to this number.", brand.Name, ticket.ID)
		first, err := firstText(ctx, r.Phone)
		if err != nil {
			return err
		}
		if first {
			body += " Msg & data rates may apply. Reply STOP to opt out, HELP for help."
		}
		if err := queueText(ctx, r.Phone, &ticket.ID, nil, body); err != nil {
			return err
		}
	}

	return nil
}

func firstText(ctx context.Context, phone string) (bool, error) {
	texted, err := model.Query[TextMessage]().WhereEq("phone", phone).WhereEq("direction", Outgoing).Exists(ctx)
	return !texted, err
}

// replyToClient sends a staff reply to the client on the ticket's channel.
func replyToClient(ctx context.Context, e TicketReplied) error {
	if !e.Author.IsStaff() {
		return nil
	}
	reach, err := reachFor(ctx, e.Ticket)
	if err != nil {
		return err
	}

	if len(reach.Texts) > 0 {
		body, err := replyText(ctx, e)
		if err != nil {
			return err
		}
		for _, r := range reach.Texts {
			if err := queueText(ctx, r.Phone, &e.Ticket.ID, &e.Author.ID, body); err != nil {
				return err
			}
		}
		return nil
	}

	message := ClientReplyMail{
		TicketID: e.Ticket.ID,
		ReplyID:  e.Reply.ID,
		Subject:  e.Ticket.Subject,
		Author:   e.Author.Name,
		Body:     e.Reply.Body,
		URL:      portalURL(ctx, e.Ticket),
	}
	if len(reach.fallback) > 0 {
		return mail.To(reach.fallback...).Queue(ctx, message)
	}
	for _, r := range reach.Emails {
		if err := send(ctx, e.Ticket.ID, r.UserID, mail.Address{Name: r.Name, Email: r.Address}, message); err != nil {
			return err
		}
	}

	return nil
}

// stillAContact is true while a login without portal access still belongs to a contact at the
// client, such as someone who texted in and then asked for email. Their emailed reply address
// keeps working, since only they received it.
func stillAContact(ctx context.Context, user models.User, clientID int64) (bool, error) {
	return model.Query[models.ClientContact]().WhereEq("user_id", user.ID).WhereEq("client_id", clientID).Exists(ctx)
}
