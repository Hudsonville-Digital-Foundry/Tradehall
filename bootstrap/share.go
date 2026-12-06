package bootstrap

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/branding"
	"tradehall/core/models"
)

type sharedUser struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsStaff bool   `json:"is_staff"`
}

func share(r *web.Request) (inertia.Props, error) {
	brand, err := branding.Current(r)
	if err != nil {
		return nil, err
	}

	props := inertia.Props{
		"name":              brand.Name,
		"brand":             brand,
		"auth.user":         nil,
		"navigation":        []core.NavItem{},
		"client_tabs":       []core.Link{},
		"settings_sections": []core.SettingsSection{},
		"status":            r.Session().Get("status"),
	}

	if props["custom_html"], err = customHTML(r); err != nil {
		return nil, err
	}

	user := models.CurrentUser(r)
	if user == nil {
		return props, nil
	}

	registry := core.RegistryFrom(r)
	props["auth.user"] = sharedUser{ID: user.ID, Name: user.Name, Email: user.Email, IsStaff: user.IsStaff()}

	// Lazy, so the menu's badges count after the handler runs, such as a chat it just marked read.
	props["navigation"] = inertia.Lazy(func(context.Context) ([]core.NavItem, error) {
		return navigation(r, registry, user)
	})

	if clientID, err := strconv.ParseInt(r.PathValue("client"), 10, 64); err == nil && user.IsStaff() {
		if props["client_tabs"], err = registry.ClientTabsFor(r, user, clientID); err != nil {
			return nil, err
		}
	}

	if strings.HasPrefix(r.URL.Path, "/settings") {
		if props["settings_sections"], err = registry.SettingsFor(r, user); err != nil {
			return nil, err
		}
	}

	return props, nil
}

func navigation(r *web.Request, registry *core.Registry, user *models.User) ([]core.NavItem, error) {
	items := []core.NavItem{{Label: "Home", Href: "/portal"}}

	if user.IsStaff() {
		items = []core.NavItem{{Label: "Dashboard", Href: "/"}}

		canViewClients, err := user.Can(r, "clients.view")
		if err != nil {
			return nil, err
		}
		if canViewClients {
			items = append(items, core.NavItem{Label: "Clients", Href: "/clients"})
		}
	}

	modules, err := registry.NavigationFor(r, user)
	if err != nil {
		return nil, err
	}
	items = append(items, modules...)

	return append(items, core.NavItem{Label: "Settings", Href: "/settings"}), nil
}
