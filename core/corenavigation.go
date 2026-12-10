package core

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/search"
)

func coreNavigation(user *models.User) []NavItem {
	if !user.IsStaff() {
		return []NavItem{
			{Label: "Home", Href: "/portal", Icon: "home"},
			{Label: "Settings", Href: "/settings", Icon: "settings", Order: 1000},
		}
	}

	return []NavItem{
		{Label: "Dashboard", Href: "/", Icon: "layout-dashboard"},
		{Label: "Clients", Href: "/clients", Group: NavWork, Icon: "users", Order: 10, Permission: "clients.view"},
		{Label: "Settings", Href: "/settings", Group: NavAdmin, Icon: "settings", Order: 90},
	}
}

func coreQuickActions() []QuickAction {
	return []QuickAction{{Key: "clients.create", Label: "New client", Href: "/clients/create", Icon: "users", Permission: "clients.manage"}}
}

func coreSearch() []search.Source {
	return []search.Source{{Permission: "clients.view", Find: findClients}, {Permission: "clients.view", Find: findContacts}}
}

func findClients(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := access.ScopeClients(ctx, user, "clients.view")
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(query)
	clients, err := model.Query[models.Client]().Scope(visible).
		WhereGroup(func(q *model.Builder[models.Client]) *model.Builder[models.Client] {
			return q.WhereLike("name", pattern, false).OrWhereLike("email", pattern, false).OrWhereLike("phone", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	results := []search.Result{}
	for _, client := range clients {
		detail := ""
		if client.Email != nil {
			detail = *client.Email
		}
		if client.ArchivedAt != nil {
			detail = strings.TrimPrefix(detail+", archived", ", ")
		}
		results = append(results, search.Result{Kind: "Client", Title: client.Name, Detail: detail, Href: "/clients/" + strconv.FormatInt(client.ID, 10)})
	}

	return results, nil
}

// findContacts finds the people at clients, so staff can look someone up by name, email, or phone.
func findContacts(ctx context.Context, user *models.User, query string) ([]search.Result, error) {
	visible, err := access.Scope[models.ClientContact](ctx, user, "clients.view", access.ClientOwned)
	if err != nil {
		return nil, err
	}
	pattern := search.Pattern(query)
	contacts, err := model.Query[models.ClientContact]().Scope(visible).
		WhereGroup(func(q *model.Builder[models.ClientContact]) *model.Builder[models.ClientContact] {
			return q.WhereLike("name", pattern, false).OrWhereLike("email", pattern, false).OrWhereLike("phone", pattern, false)
		}).
		OrderBy("name").Limit(search.Limit).Get(ctx)
	if err != nil {
		return nil, err
	}

	ids := []int64{}
	for _, contact := range contacts {
		ids = append(ids, contact.ClientID)
	}
	clients, err := model.Query[models.Client]().WhereIn("id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, client := range clients {
		names[client.ID] = client.Name
	}

	results := []search.Result{}
	for _, contact := range contacts {
		detail := names[contact.ClientID]
		if contact.Title != nil {
			detail = *contact.Title + ", " + detail
		}
		results = append(results, search.Result{
			Kind: "Contact", Title: contact.Name, Detail: detail, Href: "/clients/" + strconv.FormatInt(contact.ClientID, 10),
		})
	}

	return results, nil
}
