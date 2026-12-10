package sidebar

import (
	"context"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/preferences"
)

const layoutKey = "sidebar.layout"

// Layout is how a person arranged their sidebar: headings in Groups order, entries by href in
// Order within their heading, and Hidden entries left out. Anything not listed keeps the server's
// order after the listed ones, so new modules still show up.
type Layout struct {
	Groups []string `json:"groups"`
	Order  []string `json:"order"`
	Hidden []string `json:"hidden"`
}

func (f *Layout) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Groups, rule.Max(50), rule.Each(rule.Max(60))),
		rule.Field(&f.Order, rule.Max(200), rule.Each(rule.Max(200))),
		rule.Field(&f.Hidden, rule.Max(200), rule.Each(rule.Max(200))),
	)
}

// For returns the person's sidebar arrangement, empty when they never changed it.
func For(ctx context.Context, user *models.User) (Layout, error) {
	layout, _, err := preferences.Get[Layout](ctx, user.ID, layoutKey)
	if layout.Groups == nil {
		layout.Groups = []string{}
	}
	if layout.Order == nil {
		layout.Order = []string{}
	}
	if layout.Hidden == nil {
		layout.Hidden = []string{}
	}

	return layout, err
}

// Update handles PUT /sidebar/layout.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Layout]()
	if err != nil {
		return web.Fail(err)
	}
	if err := preferences.Put(r, models.CurrentUser(r).ID, layoutKey, form); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
