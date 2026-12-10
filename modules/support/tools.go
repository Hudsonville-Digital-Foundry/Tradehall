package support

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	statusSchema := map[string]any{"type": "string", "enum": statuses}
	prioritySchema := map[string]any{"type": "string", "enum": priorities}

	return []tools.Tool{
		{
			Name: "support_list_tickets", Module: "support", Title: "List tickets",
			Description: "List support tickets, most recently active first. Filter by status (open means waiting " +
				"on staff, waiting means waiting on the client), by client, or to tickets assigned to you.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status":         statusSchema,
					"client_id":      map[string]any{"type": "integer"},
					"assigned_to_me": map[string]any{"type": "boolean"},
					"limit":          map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				},
			},
			Permission: viewTickets, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "support_get_ticket", Module: "support", Title: "Read a ticket",
			Description: "A ticket with its full conversation, including internal notes the client can't see, and " +
				"reach: who a staff reply goes to and whether by email or text. Each reply lists its attachments; " +
				"look at one with support_get_attachment. reply_emails, keyed by reply ID, says when each emailed staff reply went " +
				"out, whether it arrived, and, with open and click tracking on, when it was first opened and clicked (opens in " +
				"machine_opens were Apple Mail's privacy protection, not a person reading).",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"ticket_id": map[string]any{"type": "integer"}},
				"required":   []string{"ticket_id"},
			},
			Permission: viewTickets, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "support_get_attachment", Module: "support", Title: "Look at a ticket attachment",
			Description: "Open a file attached to a ticket reply, such as a client's screenshot or a PDF they sent. " +
				"Pictures and PDFs come back for you to see (large pictures are shrunk), and text files such as " +
				"logs or CSVs come back as text. Other files return their details only. Find attachment IDs in " +
				"support_get_ticket.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ticket_id":     map[string]any{"type": "integer"},
					"attachment_id": map[string]any{"type": "integer"},
				},
				"required": []string{"ticket_id", "attachment_id"},
			},
			Permission: viewTickets, Effect: tools.Read, Run: attachmentTool,
		},
		{
			Name: "support_reply", Module: "support", Title: "Reply to a ticket",
			Description: "Reply on a ticket. A reply is emailed or texted to the client, on the ticket's channel, " +
				"and moves the ticket to waiting on the client, so confirm the wording with the user first. Set " +
				"internal to true for a note only staff see.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ticket_id": map[string]any{"type": "integer"},
					"body":      map[string]any{"type": "string"},
					"internal":  map[string]any{"type": "boolean", "default": false},
				},
				"required": []string{"ticket_id", "body"},
			},
			Permission: manageTickets, Effect: tools.Write, Run: replyTool,
		},
		{
			Name: "support_open_ticket", Module: "support", Title: "Open a ticket",
			Description: "Open a ticket for a client, such as for a request that came in by phone or email.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id": map[string]any{"type": "integer"},
					"subject":   map[string]any{"type": "string"},
					"body":      map[string]any{"type": "string", "description": "The request, in the client's words where possible."},
					"priority":  prioritySchema,
				},
				"required": []string{"client_id", "subject", "body"},
			},
			Permission: manageTickets, Effect: tools.Write, Run: openTool,
		},
		{
			Name: "support_set_channel", Module: "support", Title: "Switch how a ticket's replies go out",
			Description: "Move a ticket's replies to email or text messages, such as when the client asks to be " +
				"emailed instead of texted. It also clears a switch the client seemed to ask for that's waiting " +
				"for staff (channel_request on the ticket); pass the ticket's current channel to keep it. Refused " +
				"when nobody on the ticket has an address for that channel or their number replied STOP.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ticket_id": map[string]any{"type": "integer"},
					"channel":   map[string]any{"type": "string", "enum": models.ReplyChannels},
				},
				"required": []string{"ticket_id", "channel"},
			},
			Permission: manageTickets, Effect: tools.Write, Run: channelTool,
		},
		{
			Name: "support_update_ticket", Module: "support", Title: "Update a ticket",
			Description: "Change a ticket's status, priority, or assignee. Leave out what shouldn't change. Assign " +
				"only to staff; use clients_get or support_get_ticket to find their user IDs.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ticket_id":   map[string]any{"type": "integer"},
					"status":      statusSchema,
					"priority":    prioritySchema,
					"assignee_id": map[string]any{"type": []string{"integer", "null"}},
				},
				"required": []string{"ticket_id"},
			},
			Permission: manageTickets, Effect: tools.Write, Run: changeTool,
		},
	}
}

func checkStatus(status *Status) error {
	if status != nil && !slices.Contains(statuses, *status) {
		return tools.InvalidInput("status must be open, waiting, or closed.")
	}

	return nil
}

func checkPriority(priority *Priority) error {
	if priority != nil && !slices.Contains(priorities, *priority) {
		return tools.InvalidInput("priority must be low, normal, high, or urgent.")
	}

	return nil
}

type filter struct {
	Status       *Status `json:"status"`
	ClientID     *int64  `json:"client_id"`
	AssignedToMe bool    `json:"assigned_to_me"`
	Limit        *int    `json:"limit"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[filter](call)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(input.Status); err != nil {
		return nil, err
	}

	visible, err := visibleTickets(ctx, call.User, viewTickets)
	if err != nil {
		return nil, err
	}
	query := model.Query[Ticket]().Scope(visible).With("client").OrderByDesc("updated_at")
	if input.Status != nil {
		query = query.WhereEq("status", *input.Status)
	}
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.AssignedToMe {
		query = query.WhereEq("assignee_id", call.User.ID)
	}

	limit := 25
	if input.Limit != nil {
		limit = max(1, min(*input.Limit, 100))
	}

	tickets, err := query.Limit(limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"tickets": tickets}, nil
}

type ticketID struct {
	TicketID int64 `json:"ticket_id"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[ticketID](call)
	if err != nil {
		return nil, err
	}
	ticket, err := find(ctx, call.User, input.TicketID, viewTickets)
	if err != nil {
		return nil, err
	}

	client, err := model.Find[models.Client](ctx, ticket.ClientID)
	if err != nil {
		return nil, err
	}
	replies, err := model.Query[TicketReply]().With("user", "attachments").WhereEq("ticket_id", ticket.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	reach, err := reachFor(ctx, ticket)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(replies))
	for i, reply := range replies {
		ids[i] = reply.ID
	}
	emails, err := mailers.EmailsFor(ctx, TrackedReply, ids...)
	if err != nil {
		return nil, err
	}

	return map[string]any{"ticket": ticket, "client": client, "replies": replies, "reach": reach, "reply_emails": emails}, nil
}

type replyInput struct {
	TicketID int64  `json:"ticket_id"`
	Body     string `json:"body"`
	Internal bool   `json:"internal"`
}

func replyTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[replyInput](call)
	if err != nil {
		return nil, err
	}
	ticket, err := find(ctx, call.User, input.TicketID, manageTickets)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Body) == "" {
		return nil, tools.InvalidInput("The reply is empty.")
	}

	reply, err := Reply(ctx, &ticket, call.User, input.Body, input.Internal)
	if err != nil {
		return nil, err
	}

	return map[string]any{"ticket": ticket, "reply": reply}, nil
}

type newTicket struct {
	ClientID int64     `json:"client_id"`
	Subject  string    `json:"subject"`
	Body     string    `json:"body"`
	Priority *Priority `json:"priority"`
}

func openTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newTicket](call)
	if err != nil {
		return nil, err
	}
	if err := checkPriority(input.Priority); err != nil {
		return nil, err
	}
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if allowed, err := mayOpenFor(ctx, call.User, input.ClientID); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("client")
	}

	priority := Normal
	if input.Priority != nil {
		priority = *input.Priority
	}

	ticket, err := OpenTicket(ctx, input.ClientID, call.User, input.Subject, input.Body, priority)
	if err != nil {
		return nil, err
	}

	return map[string]any{"ticket": ticket}, nil
}

type change struct {
	TicketID int64     `json:"ticket_id"`
	Status   *Status   `json:"status"`
	Priority *Priority `json:"priority"`
	// AssigneeID is left out to keep the assignee, and null to unassign.
	AssigneeID jsontext.Value `json:"assignee_id"`
}

func changeTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[change](call)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(input.Status); err != nil {
		return nil, err
	}
	if err := checkPriority(input.Priority); err != nil {
		return nil, err
	}

	ticket, err := find(ctx, call.User, input.TicketID, manageTickets)
	if err != nil {
		return nil, err
	}

	values := db.Values{}
	if input.Status != nil {
		values["status"] = *input.Status
	}
	if input.Priority != nil {
		values["priority"] = *input.Priority
	}
	if len(input.AssigneeID) > 0 {
		var assigneeID *int64
		if err := json.Unmarshal(input.AssigneeID, &assigneeID); err != nil {
			return nil, tools.InvalidInput("assignee_id must be a user ID or null.")
		}
		if assigneeID != nil {
			assignee, err := model.Find[models.User](ctx, *assigneeID)
			if db.IsNotFound(err) {
				return nil, tools.NotFound("user")
			} else if err != nil {
				return nil, err
			}
			if !assignee.IsStaff() {
				return nil, tools.InvalidInput("Tickets can only be assigned to staff.")
			}
		}
		values["assignee_id"] = assigneeID
	}

	if err := Change(ctx, &ticket, values); err != nil {
		return nil, err
	}

	return map[string]any{"ticket": ticket}, nil
}

type channelInput struct {
	TicketID int64               `json:"ticket_id"`
	Channel  models.ReplyChannel `json:"channel"`
}

func channelTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[channelInput](call)
	if err != nil {
		return nil, err
	}
	ticket, err := find(ctx, call.User, input.TicketID, manageTickets)
	if err != nil {
		return nil, err
	}
	err = SetChannel(ctx, &ticket, input.Channel, call.User)
	if problem, ok := errors.AsType[*ChannelProblem](err); ok {
		return nil, tools.InvalidInput(problem.Message)
	} else if err != nil {
		return nil, err
	}
	reach, err := reachFor(ctx, ticket)
	if err != nil {
		return nil, err
	}

	return map[string]any{"ticket": ticket, "reach": reach}, nil
}
