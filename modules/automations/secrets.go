package automations

import (
	"net/http"
	"regexp"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
)

var secretName = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

func secretsIndex(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	secrets, err := model.Query[Secret]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Automations/Secrets", inertia.Props{"secrets": secrets})
}

type SecretForm struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
}

func (f *SecretForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Value, rule.Required, rule.Max(4000)),
		rule.Field(&f.Description, rule.Max(200)),
	)
}

// storeSecret saves a secret, replacing the value of one with the same name.
func storeSecret(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, Permission); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[SecretForm]()
	if err != nil {
		return web.Fail(err)
	}
	name := strings.ToLower(strings.TrimSpace(form.Name))
	if !secretName.MatchString(name) {
		return web.Invalid("name", "Use lowercase letters, digits, and underscores, starting with a letter, such as mailchimp_key.")
	}
	var description *string
	if text := strings.TrimSpace(form.Description); text != "" {
		description = &text
	}

	existing, err := model.Query[Secret]().WhereEq("name", name).First(r)
	switch {
	case db.IsNotFound(err):
		secret := Secret{Name: name, Description: description, CreatedBy: &user.ID}
		secret.Value.Value = form.Value
		err = model.Create(r, &secret)
	case err == nil:
		err = model.Update(r, &existing, db.Values{"value": form.Value, "description": description})
	}
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Secret saved. Scripts can use it as "+name+".")

	return web.Back()
}

func destroySecret(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), Permission); err != nil {
		return web.Fail(err)
	}

	id, err := r.PathInt("secret")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if _, err := model.Query[Secret]().WhereEq("id", id).Delete(r); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Secret deleted. Automations that use it will fail until it's added again.")

	return web.Back()
}
