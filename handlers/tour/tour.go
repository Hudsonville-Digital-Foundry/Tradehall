// Package tour serves the welcome tour: its steps for the signed-in user, and how far they got.
package tour

import (
	"context"
	"regexp"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/branding"
	"tradehall/core/models"
	"tradehall/core/preferences"
)

const key = "tour"

// Progress is how far the user got. An empty Status means they never saw the tour, so it opens on
// their next page. Open means it's running, dismissed that they closed it at Step, and done that
// they finished it.
type Progress struct {
	Status string `json:"status"`
	Step   string `json:"step"`
}

var stepPattern = regexp.MustCompile(`^[a-z0-9._-]{1,80}$`)

func (f *Progress) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In("open", "dismissed", "done")),
		rule.Field(&f.Step, rule.Func(func(_ context.Context, field validation.Field) error {
			if step := field.String(); step != "" && !stepPattern.MatchString(step) {
				return field.Fail("That isn't a step of the tour.")
			}

			return nil
		})),
	)
}

// For returns the user's progress, empty when they never saw the tour.
func For(ctx context.Context, user *models.User) (Progress, error) {
	progress, _, err := preferences.Get[Progress](ctx, user.ID, key)

	return progress, err
}

// Show answers the tour with its steps for the user: the pages in their sidebar that offer a stop.
func Show(r *web.Request) *web.Response {
	steps, err := core.RegistryFrom(r).TourFor(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	brand, err := branding.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	for i, step := range steps {
		if step.Key == "welcome" {
			steps[i].Title = "Welcome to " + brand.Name
		}
	}

	return web.JSON(map[string]any{"steps": steps})
}

// Update saves how far the user got, so the tour opens only once and a closed tour can resume.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Progress]()
	if err != nil {
		return web.Fail(err)
	}

	if err := preferences.Put(r, models.CurrentUser(r).ID, key, form); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
