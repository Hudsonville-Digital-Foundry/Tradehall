package dashboard

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/preferences"
)

const layoutKey = "dashboard.layout"

// Layout is how a person arranged their dashboard. Widgets are named "stat:<label>" or
// "list:<title>"; ones missing from Order keep the server's order after the ordered ones.
type Layout struct {
	Order  []string `json:"order"`
	Hidden []string `json:"hidden"`
}

func (f *Layout) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Order, rule.Max(100), rule.Each(rule.Max(120))),
		rule.Field(&f.Hidden, rule.Max(100), rule.Each(rule.Max(120))),
	)
}

func layoutFor(ctx context.Context, user *models.User) (Layout, error) {
	layout, _, err := preferences.Get[Layout](ctx, user.ID, layoutKey)
	if layout.Order == nil {
		layout.Order = []string{}
	}
	if layout.Hidden == nil {
		layout.Hidden = []string{}
	}

	return layout, err
}

// UpdateLayout handles PUT /dashboard/layout: the person's own order and hidden widgets.
func UpdateLayout(r *web.Request) *web.Response {
	form, err := r.Validate[Layout]()
	if err != nil {
		return web.Fail(err)
	}
	if err := preferences.Put(r, models.CurrentUser(r).ID, layoutKey, form); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
