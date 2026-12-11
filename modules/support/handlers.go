package support

import (
	"errors"
	"fmt"
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/broadcast"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/lists"
	"tradehall/core/live"
	"tradehall/core/mailers"
	"tradehall/core/models"
)

type TicketChanges struct {
	Status     Status   `json:"status"`
	Priority   Priority `json:"priority"`
	AssigneeID *int64   `json:"assignee_id"`
}

func (f *TicketChanges) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In(statuses...)),
		rule.Field(&f.Priority, rule.Required, rule.In(priorities...)),
		rule.Field(&f.AssigneeID, model.Exists[models.User]()),
	)
}

type TicketChannel struct {
	Channel models.ReplyChannel `json:"channel"`
}

func (f *TicketChannel) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Channel, rule.Required, rule.In(models.ReplyChannels...)))
}

type StaffReply struct {
	Body        string        `json:"body"`
	Internal    bool          `json:"internal"`
	Attachments []*web.Upload `json:"attachments"`
}

func (f *StaffReply) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(20000)),
		rule.Field(&f.Attachments, rule.Max(maxAttachments), rule.Each(rule.Max(maxAttachmentKB))),
	)
}

type NewTicket struct {
	Subject     string        `json:"subject"`
	Body        string        `json:"body"`
	Priority    Priority      `json:"priority"`
	Attachments []*web.Upload `json:"attachments"`
}

func (f *NewTicket) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Subject, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Max(20000)),
		rule.Field(&f.Priority, rule.Required, rule.In(priorities...)),
		rule.Field(&f.Attachments, rule.Max(maxAttachments), rule.Each(rule.Max(maxAttachmentKB))),
	)
}

// StaffTicket is a ticket staff open for a client, such as for a request that came in by phone.
type StaffTicket struct {
	ClientID int64 `json:"client_id"`
	NewTicket
}

func (f *StaffTicket) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Subject, rule.Required, rule.Max(255)),
		rule.Field(&f.Body, rule.Required, rule.Max(20000)),
		rule.Field(&f.Priority, rule.Required, rule.In(priorities...)),
		rule.Field(&f.Attachments, rule.Max(maxAttachments), rule.Each(rule.Max(maxAttachmentKB))),
	)
}

type CreateQuery struct {
	Client *int64 `json:"client"`
}

type ClientReply struct {
	Body        string        `json:"body"`
	Attachments []*web.Upload `json:"attachments"`
}

func (f *ClientReply) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(20000)),
		rule.Field(&f.Attachments, rule.Max(maxAttachments), rule.Each(rule.Max(maxAttachmentKB))),
	)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewTickets); err != nil {
		return web.Fail(err)
	}

	visible, err := visibleTickets(r, user, viewTickets)
	if err != nil {
		return web.Fail(err)
	}
	spec, err := ticketList(r, user)
	if err != nil {
		return web.Fail(err)
	}
	custom := fields.ListFrom(r.URL.Query())
	query, err := fields.Apply(r, model.Query[Ticket]().Scope(visible).With("client").With("assignee"), "ticket", custom)
	if err != nil {
		return web.Fail(err)
	}
	tickets, list, err := lists.Get(r, query, spec)
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.ListPageFor(r, "ticket", custom, fields.IDs(tickets, func(t Ticket) int64 { return t.ID }))
	if err != nil {
		return web.Fail(err)
	}

	canCreate, err := user.Can(r, manageTickets)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/Index", inertia.Props{
		"can_create":    canCreate,
		"can_manage":    canCreate,
		"tickets":       live.Prop(tickets, ticketsChannel, TicketChanged{}),
		"list":          live.Prop(list, ticketsChannel, TicketChanged{}),
		"custom_fields": live.Prop(customFields, ticketsChannel, TicketChanged{}),
		"user_id":       user.ID,
		"inbound_email": laravel.ServicesOf[*Support](r).inbound.enabled(),
	})
}

func ticketList(r *web.Request, user *models.User) (lists.Spec[Ticket], error) {
	clients, err := access.ScopeClients(r, user, viewTickets)
	if err != nil {
		return lists.Spec[Ticket]{}, err
	}
	client, err := lists.ClientFilter[Ticket](r, clients, "tickets.client_id")
	if err != nil {
		return lists.Spec[Ticket]{}, err
	}
	status := lists.Is[Ticket]("status", "Status", "tickets.status", lists.Options(string(StatusOpen), string(StatusWaiting), string(StatusClosed))...)
	status.Options = append(status.Options, lists.Option{Value: "", Label: "All"})
	status.Default, status.Tabs = string(StatusOpen), true

	return lists.Spec[Ticket]{
		SearchPlaceholder: "Find a ticket or client",
		Search: func(q *model.Builder[Ticket], pattern string) *model.Builder[Ticket] {
			return lists.OrClientNamed(q.WhereLike("tickets.subject", pattern, false), "tickets.client_id", pattern)
		},
		Sorts: map[string]string{
			"subject":  "lower(tickets.subject)",
			"client":   lists.ClientName("tickets.client_id"),
			"priority": "case tickets.priority when 'urgent' then 4 when 'high' then 3 when 'normal' then 2 else 1 end",
			"updated":  "tickets.updated_at",
			"created":  "tickets.created_at",
		},
		Sort: "updated", Direction: "desc", Tiebreak: "tickets.id",
		Filters: []lists.Filter[Ticket]{
			status,
			lists.Is[Ticket]("priority", "Priority", "tickets.priority", lists.Options("urgent", "high", "normal", "low")...),
			lists.Assignee[Ticket](user, "tickets.assignee_id", "Assigned to"),
			client,
		},
	}, nil
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTickets); err != nil {
		return web.Fail(err)
	}

	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	choices, err := access.ScopeClients(r, models.CurrentUser(r), manageTickets)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := model.Query[models.Client]().Scope(choices).Scope(models.Unarchived).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/Create", inertia.Props{"clients": clients, "client_id": query.Client})
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[StaffTicket]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := mayOpenFor(r, user, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}
	attachments, err := fromUploads(input.Attachments)
	if err != nil {
		return web.Fail(err)
	}
	ticket, err := OpenTicket(r, input.ClientID, user, input.Subject, input.Body, input.Priority, attachments...)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/tickets/%d", ticket.ID))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewTickets); err != nil {
		return web.Fail(err)
	}

	ticket, err := staffTicket(r, viewTickets)
	if err != nil {
		return web.Fail(err)
	}
	client, err := model.Find[models.Client](r, ticket.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	replies, err := model.Query[TicketReply]().With("user", "attachments").WhereEq("ticket_id", ticket.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	staff, err := model.Query[models.User]().WhereNull("client_id").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageTickets)
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PanelFor(r, user, "ticket", ticket.ID)
	if err != nil {
		return web.Fail(err)
	}
	reach, err := reachFor(r, ticket)
	if err != nil {
		return web.Fail(err)
	}

	callBack, err := callBackTarget(r, ticket, canManage)
	if err != nil {
		return web.Fail(err)
	}

	tracking, err := mailers.CurrentTracking(r)
	if err != nil {
		return web.Fail(err)
	}
	replyIDs := make([]int64, len(replies))
	for i, reply := range replies {
		replyIDs[i] = reply.ID
	}
	replyEmails, err := mailers.EmailsFor(r, TrackedReply, replyIDs...)
	if err != nil {
		return web.Fail(err)
	}

	changes := broadcast.Private(fmt.Sprintf("support.tickets.%d", ticket.ID))

	return inertia.Render("Support/Show", inertia.Props{
		"email_tracking": tracking,
		"reply_emails":   live.Prop(replyEmails, changes, TicketChanged{}),
		"call_back":      callBack,
		"reach":          live.Prop(reach, changes, TicketChanged{}),
		"ticket":         live.Prop(ticket, changes, TicketChanged{}),
		"client":         client,
		"replies":        live.Prop(rendered(replies), changes, TicketChanged{}),
		"staff":          staff,
		"can_manage":     canManage,
		"custom_fields":  live.Prop(customFields, changes, TicketChanged{}),
	})
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTickets); err != nil {
		return web.Fail(err)
	}

	ticket, err := staffTicket(r, manageTickets)
	if err != nil {
		return web.Fail(err)
	}
	changes, err := r.Validate[TicketChanges]()
	if err != nil {
		return web.Fail(err)
	}

	if changes.AssigneeID != nil {
		assignee, err := model.Find[models.User](r, *changes.AssigneeID)
		if err != nil {
			return web.Fail(err)
		}
		if !assignee.IsStaff() {
			return web.Invalid("assignee_id", "Tickets can only be assigned to staff.")
		}
	}

	err = Change(r, &ticket, db.Values{
		"status":      changes.Status,
		"priority":    changes.Priority,
		"assignee_id": changes.AssigneeID,
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Ticket updated.")

	return web.Back()
}

// updateChannel moves a ticket's replies to email or text, or keeps them where they are when staff
// turn down a switch the client seemed to ask for.
func updateChannel(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}
	ticket, err := staffTicket(r, manageTickets)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TicketChannel]()
	if err != nil {
		return web.Fail(err)
	}
	if failed := setChannel(r, &ticket, input.Channel, user); failed != nil {
		return failed
	}

	return web.Redirect(ticketPath(ticket))
}

func setChannel(r *web.Request, ticket *Ticket, channel models.ReplyChannel, by *models.User) *web.Response {
	err := SetChannel(r, ticket, channel, by)
	if problem, ok := errors.AsType[*ChannelProblem](err); ok {
		return web.Invalid("channel", problem.Message)
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Replies on this ticket now go by "+channelWords(channel)+".")

	return nil
}

func storeReply(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageTickets); err != nil {
		return web.Fail(err)
	}

	ticket, err := staffTicket(r, manageTickets)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[StaffReply]()
	if err != nil {
		return web.Fail(err)
	}

	attachments, err := fromUploads(input.Attachments)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := Reply(r, &ticket, user, input.Body, input.Internal, attachments...); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(ticketPath(ticket))
}

// clientIndex is the Tickets tab on a client's page.
func clientIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), viewTickets); err != nil {
		return web.Fail(err)
	}

	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	visible, err := visibleTickets(r, models.CurrentUser(r), viewTickets)
	if err != nil {
		return web.Fail(err)
	}
	tickets, err := model.Query[Ticket]().Scope(visible).WhereEq("client_id", client.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	canCreate, err := models.CurrentUser(r).Can(r, manageTickets)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/ClientTab", inertia.Props{
		"client": client, "tickets": live.Prop(tickets, ticketsChannel, TicketChanged{}), "can_create": canCreate,
	})
}

func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	clientID, ok, err := access.PortalClient(r, user, portalTickets)
	if err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}

	visible, err := access.Scope[Ticket](r, user, portalTickets, ticketResource)
	if err != nil {
		return web.Fail(err)
	}
	tickets, err := model.Query[Ticket]().Scope(visible).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	changes := broadcast.Private(fmt.Sprintf("support.portal.clients.%d", clientID))

	return inertia.Render("Support/Portal/Index", inertia.Props{"tickets": live.Prop(tickets, changes, TicketChanged{})})
}

func portalCreate(r *web.Request) *web.Response {
	if _, failed := portalOpener(r, models.CurrentUser(r)); failed != nil {
		return failed
	}

	return inertia.Render("Support/Portal/Create", nil)
}

func portalStore(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	clientID, failed := portalOpener(r, user)
	if failed != nil {
		return failed
	}

	input, err := r.Validate[NewTicket]()
	if err != nil {
		return web.Fail(err)
	}

	attachments, err := fromUploads(input.Attachments)
	if err != nil {
		return web.Fail(err)
	}
	ticket, err := OpenTicket(r, clientID, user, input.Subject, input.Body, input.Priority, attachments...)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(portalTicketPath(ticket))
}

func portalTicketPath(ticket Ticket) string {
	return fmt.Sprintf("/portal/tickets/%d", ticket.ID)
}

// portalTicket loads the route's ticket when the contact's portal access reaches it.
func portalTicket(r *web.Request, user *models.User) (Ticket, *web.Response) {
	ticket, err := model.FromRoute[Ticket](r, "ticket")
	if err != nil {
		return ticket, web.Fail(err)
	}
	if user.IsStaff() {
		return ticket, web.Abort(http.StatusNotFound)
	}
	if err := access.AuthorizeRecord(r, user, portalTickets, ticketRecord(ticket)); err != nil {
		return ticket, web.Fail(err)
	}

	return ticket, nil
}

// portalOpener is the client a contact opens tickets for, when their portal access lets them.
func portalOpener(r *web.Request, user *models.User) (int64, *web.Response) {
	if user.ClientID == nil {
		return 0, web.Abort(http.StatusNotFound)
	}
	if allowed, err := access.MayUseForClient(r, user, portalTickets, *user.ClientID); err != nil {
		return 0, web.Fail(err)
	} else if !allowed {
		return 0, web.Abort(http.StatusNotFound)
	}

	return *user.ClientID, nil
}

func portalShow(r *web.Request) *web.Response {
	ticket, failed := portalTicket(r, models.CurrentUser(r))
	if failed != nil {
		return failed
	}

	replies, err := model.Query[TicketReply]().
		With("user", "attachments").
		WhereEq("ticket_id", ticket.ID).
		WhereEq("internal", false).
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	customFields, err := fields.PortalPanelFor(r, "ticket", ticket.ID)
	if err != nil {
		return web.Fail(err)
	}

	reach, err := reachFor(r, ticket)
	if err != nil {
		return web.Fail(err)
	}
	canText, err := servicesOf(r).CanText(r)
	if err != nil {
		return web.Fail(err)
	}

	changes := broadcast.Private(fmt.Sprintf("support.portal.tickets.%d", ticket.ID))

	return inertia.Render("Support/Portal/Show", inertia.Props{
		"ticket":        live.Prop(ticket, changes, TicketChanged{}),
		"replies":       live.Prop(rendered(replies), changes, TicketChanged{}),
		"custom_fields": customFields,
		"reach":         live.Prop(portalReach(reach), changes, TicketChanged{}),
		"can_text":      canText,
	})
}

// portalReach tells the client how they'll hear back, without other people's addresses.
func portalReach(reach Reach) map[string]any {
	to := []string{}
	for _, e := range reach.Emails {
		to = append(to, e.Address)
	}
	for _, t := range reach.Texts {
		to = append(to, t.Formatted)
	}

	return map[string]any{"channel": reach.Channel, "to": to}
}

func portalUpdateChannel(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	ticket, failed := portalTicket(r, user)
	if failed != nil {
		return failed
	}
	input, err := r.Validate[TicketChannel]()
	if err != nil {
		return web.Fail(err)
	}
	err = SetChannel(r, &ticket, input.Channel, user)
	if _, ok := errors.AsType[*ChannelProblem](err); ok && input.Channel == models.ReplyByText {
		return web.Invalid("channel", "We can't text you about this ticket. Add a mobile number under Settings > Profile, or keep email.")
	} else if ok {
		return web.Invalid("channel", "We don't have an email address for you. Add one under Settings > Profile.")
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "We'll reply by "+channelWords(input.Channel)+".")

	return web.Redirect(portalTicketPath(ticket))
}

func portalReply(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	ticket, failed := portalTicket(r, user)
	if failed != nil {
		return failed
	}

	input, err := r.Validate[ClientReply]()
	if err != nil {
		return web.Fail(err)
	}
	attachments, err := fromUploads(input.Attachments)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := Reply(r, &ticket, user, input.Body, false, attachments...); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(portalTicketPath(ticket))
}

// inboundIndex lists the latest email the support address received and what became of each, so
// staff can follow up on mail that didn't become a ticket.
func inboundIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageTickets); err != nil {
		return web.Fail(err)
	}

	emails, err := model.Query[InboundEmail]().OrderByDesc("id").Limit(100).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Support/InboundEmail", inertia.Props{
		"emails":  emails,
		"address": laravel.ServicesOf[*Support](r).inbound.Address,
	})
}
