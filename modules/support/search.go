package support

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/search"
)

func (*Support) Search() []search.Source {
	return []search.Source{{Permission: viewTickets, Find: findTickets}}
}

// findTickets matches a ticket's subject, or its number written as "12" or "#12".
func findTickets(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := visibleTickets(ctx, user, viewTickets)
	if err != nil {
		return nil, err
	}
	tickets := model.Query[Ticket]().Scope(visible).With("client")
	if id, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(query), "#"), 10, 64); err == nil {
		tickets = tickets.WhereGroup(func(q *model.Builder[Ticket]) *model.Builder[Ticket] {
			return q.WhereEq("id", id).OrWhereLike("subject", search.Pattern(query), false)
		})
	} else {
		tickets = tickets.WhereLike("subject", search.Pattern(query), false)
	}

	found, err := tickets.OrderByDesc("updated_at").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, ticket := range found {
		results = append(results, search.Result{
			Kind:   "Ticket",
			Title:  ticket.Subject,
			Detail: fmt.Sprintf("#%d · %s", ticket.ID, search.ClientName(ticket.Client)),
			Href:   fmt.Sprintf("/tickets/%d", ticket.ID),
		})
	}

	return results, nil
}
