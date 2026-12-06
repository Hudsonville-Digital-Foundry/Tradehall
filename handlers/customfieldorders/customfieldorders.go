package customfieldorders

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/models"
)

type Order struct {
	Entity string  `json:"entity"`
	Fields []int64 `json:"fields"`
}

func (f *Order) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Entity, rule.Required),
		rule.Field(&f.Fields, rule.Required, rule.Each(rule.Distinct)),
	)
}

// Update puts an entity's fields in the order given, which forms, pages, and lists follow.
func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.CustomFields); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[Order]()
	if err != nil {
		return web.Fail(err)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		for position, id := range form.Fields {
			_, err := model.Query[fields.Field]().
				WhereEq("entity", form.Entity).
				WhereEq("id", id).
				Update(ctx, db.Values{"position": position + 1})
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/custom-fields?entity=" + form.Entity)
}
