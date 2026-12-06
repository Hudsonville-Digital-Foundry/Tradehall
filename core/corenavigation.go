package core

import (
	"context"
	"strconv"

	"go.laravel.com/model"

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
	return []search.Source{{Permission: "clients.view", Find: findClients}}
}

func findClients(ctx context.Context, _ *models.User, query string) ([]search.Result, error) {
	pattern := search.Pattern(query)
	clients, err := model.Query[models.Client]().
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
		results = append(results, search.Result{Kind: "Client", Title: client.Name, Detail: detail, Href: "/clients/" + strconv.FormatInt(client.ID, 10)})
	}

	return results, nil
}
