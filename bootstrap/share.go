package bootstrap

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/impersonation"
	"tradehall/core/models"
	"tradehall/demo"
	"tradehall/handlers/pins"
	"tradehall/handlers/shortcuts"
	"tradehall/handlers/sidebar"
	"tradehall/handlers/tour"
)

type sharedUser struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsStaff bool   `json:"is_staff"`
	// CanIntegrations hides "connect it on Settings > Integrations" links from people who'd get a 403.
	CanIntegrations bool `json:"can_integrations"`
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
		"brands":            nil,
	}

	if props["custom_html"], err = customHTML(r); err != nil {
		return nil, err
	}

	user := models.CurrentUser(r)
	if user == nil {
		return props, nil
	}

	registry := core.RegistryFrom(r)
	canIntegrations, err := user.Can(r, access.Integrations)
	if err != nil {
		return nil, err
	}
	props["auth.user"] = sharedUser{ID: user.ID, Name: user.Name, Email: user.Email, IsStaff: user.IsStaff(), CanIntegrations: canIntegrations}
	if banner := impersonation.BannerFor(r, user); banner != nil {
		props["impersonation"] = banner
	}

	// Lazy, so the menu's badges count after the handler runs, such as a chat it just marked read.
	navigation := inertia.Lazy(func(ctx context.Context) ([]core.NavItem, error) {
		return registry.NavigationFor(ctx, user)
	})
	// And live, so a badge such as unread texts counts up while the page stays open.
	for _, follow := range registry.NavigationFollows(user) {
		navigation.LiveOn(follow.Channel, follow.Event).Throttle(2 * time.Second)
	}
	props["navigation"] = navigation
	if props["pins"], err = pins.For(r, user); err != nil {
		return nil, err
	}
	if props["sidebar_layout"], err = sidebar.For(r, user); err != nil {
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

	if props["brands"], err = brandsOf(r, user); err != nil {
		return nil, err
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

// brandsOf names a parent client's sub-brands, and the client itself, so its contacts' portal lists
// can say which brand a record is for. It is nil for staff and for a client without sub-brands.
func brandsOf(ctx context.Context, user *models.User) (map[int64]string, error) {
	if user.ClientID == nil {
		return nil, nil
	}
	clients, err := model.Query[models.Client]().
		WhereGroup(func(q *model.Builder[models.Client]) *model.Builder[models.Client] {
			return q.WhereEq("id", *user.ClientID).OrWhereEq("parent_id", *user.ClientID)
		}).Get(ctx)
	if err != nil || len(clients) < 2 {
		return nil, err
	}
	names := map[int64]string{}
	for _, client := range clients {
		names[client.ID] = client.Name
	}

	return names, nil
}
