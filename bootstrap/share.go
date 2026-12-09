package bootstrap

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/branding"
	"tradehall/core/impersonation"
	"tradehall/core/models"
	"tradehall/demo"
	"tradehall/handlers/pins"
	"tradehall/handlers/shortcuts"
	"tradehall/handlers/tour"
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
		"pins":              []models.Pin{},
		"quick_actions":     []core.QuickAction{},
		"shortcuts":         nil,
		"tour":              nil,
		"client_tabs":       []core.Link{},
		"settings_sections": []core.SettingsSection{},
		"status":            r.Session().Get("status"),
		"demo":              demo.Share(r, date.Now(r)),
		"impersonation":     nil,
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
	if banner := impersonation.BannerFor(r, user); banner != nil {
		props["impersonation"] = banner
	}

	// Lazy, so the menu's badges count after the handler runs, such as a chat it just marked read.
	props["navigation"] = inertia.Lazy(func(ctx context.Context) ([]core.NavItem, error) {
		return registry.NavigationFor(ctx, user)
	})
	if props["pins"], err = pins.For(r, user); err != nil {
		return nil, err
	}
	if props["quick_actions"], err = registry.QuickActionsFor(r, user); err != nil {
		return nil, err
	}
	if props["shortcuts"], err = shortcuts.For(r, user); err != nil {
		return nil, err
	}
	// The welcome tour is the contact's own, so staff viewing as them don't see or finish it.
	if props["impersonation"] == nil {
		if props["tour"], err = tour.For(r, user); err != nil {
			return nil, err
		}
	}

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
