package pins

import (
	"context"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/models"
)

// Max is the most pages a user may pin. The phone tab bar shows the first three.
const Max = 8

type NewPin struct {
	Href string `json:"href"`
}

func (f *NewPin) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Href, rule.Required, rule.Func(onTheSidebar)))
}

// onTheSidebar passes for a page in the user's own sidebar, so a pin never points somewhere the
// user can't open.
func onTheSidebar(ctx context.Context, field validation.Field) error {
	items, err := core.RegistryFrom(ctx).NavigationFor(ctx, models.CurrentUser(ctx))
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(items, func(item core.NavItem) bool { return item.Href == field.String() }) {
		return field.Fail("Only pages in your sidebar can be pinned.")
	}

	return nil
}

// For returns the user's pins, oldest first.
func For(ctx context.Context, user *models.User) ([]models.Pin, error) {
	return model.Query[models.Pin]().WhereEq("user_id", user.ID).OrderBy("id").Get(ctx)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	form, err := r.Validate[NewPin]()
	if err != nil {
		return web.Fail(err)
	}

	count, err := model.Query[models.Pin]().WhereEq("user_id", user.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= Max {
		return web.Back()
	}

	err = model.Create(r, &models.Pin{UserID: user.ID, Href: form.Href})
	if err != nil && !db.IsUniqueViolation(err) {
		return web.Fail(err)
	}

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	deleted, err := db.Table("pins").WhereEq("id", r.PathValue("pin")).WhereEq("user_id", models.CurrentUser(r).ID).Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if deleted == 0 {
		return web.Abort(http.StatusNotFound)
	}

	return web.Back()
}
