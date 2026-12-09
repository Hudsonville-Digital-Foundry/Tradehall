package support

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// ticketResource is what grant conditions on ticket permissions can test.
var ticketResource = access.Resource{
	Type:    "ticket",
	Columns: map[string]string{"client_id": "client_id", "assignee_id": "assignee_id", "status": "status", "priority": "priority"},
}

func (*Support) Resources() []access.Resource {
	return []access.Resource{ticketResource}
}

func ticketRecord(ticket Ticket) access.Record {
	return access.Record{
		"client_id": ticket.ClientID, "assignee_id": ticket.AssigneeID,
		"status": string(ticket.Status), "priority": string(ticket.Priority),
	}
}

// visibleTickets narrows a ticket query to those the user may use the permission on.
func visibleTickets(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Ticket]) *model.Builder[Ticket], error) {
	return access.Scope[Ticket](ctx, user, permission, ticketResource)
}

// staffTicket loads the route's ticket for staff whose grants for the permission reach it.
func staffTicket(r *web.Request, permission string) (Ticket, error) {
	ticket, err := model.FromRoute[Ticket](r, "ticket")
	if err != nil {
		return ticket, err
	}

	return ticket, access.AuthorizeRecord(r, models.CurrentUser(r), permission, ticketRecord(ticket))
}

// mayOpenFor says whether the user may open a ticket for the client.
func mayOpenFor(ctx context.Context, user *models.User, clientID int64) (bool, error) {
	return access.Allows(ctx, user, manageTickets, access.Record{"client_id": clientID, "assignee_id": nil, "status": string(StatusOpen), "priority": string(Normal)})
}

// find loads a ticket for a tool, as not found when the caller's grants don't reach it.
func find(ctx context.Context, user *models.User, id int64, permission string) (Ticket, error) {
	ticket, err := model.Find[Ticket](ctx, id)
	if db.IsNotFound(err) {
		return ticket, tools.NotFound("ticket")
	}
	if err != nil || user == nil {
		return ticket, err
	}
	allowed, err := access.Allows(ctx, user, permission, ticketRecord(ticket))
	if err != nil {
		return ticket, err
	}
	if !allowed {
		return ticket, tools.NotFound("ticket")
	}

	return ticket, nil
}
