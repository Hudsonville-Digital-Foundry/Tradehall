package shortcuts

import (
	"context"
	"regexp"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/preferences"
)

const key = "shortcuts"

// Shortcuts are the keyboard shortcuts a user changed from the defaults, which live in
// resources/js/lib/shortcuts.ts. A binding of "off" turns that shortcut off.
type Shortcuts struct {
	Bindings map[string]string `json:"bindings"`
	// Disabled turns every single-key shortcut off, for people whose assistive tech or typing
	// habits set them off by accident. Shortcuts with Ctrl or ⌘ still work.
	Disabled bool `json:"disabled"`
}

var (
	actionPattern  = regexp.MustCompile(`^[a-z0-9:/._-]{1,120}$`)
	step           = `((mod|ctrl|alt|shift)\+)*([a-z0-9]|f[0-9]{1,2}|space|up|down|left|right|escape|enter|backspace|delete|tab|[^\sa-z0-9+<>])`
	bindingPattern = regexp.MustCompile(`^` + step + `( ` + step + `)?$`)
)

// For returns the user's shortcuts, with no changes when they never made any.
func For(ctx context.Context, user *models.User) (Shortcuts, error) {
	shortcuts, _, err := preferences.Get[Shortcuts](ctx, user.ID, key)
	if shortcuts.Bindings == nil {
		shortcuts.Bindings = map[string]string{}
	}

	return shortcuts, err
}

func (f *Shortcuts) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Bindings, rule.Func(bindings)))
}

func bindings(_ context.Context, field validation.Field) error {
	values, _ := field.Value.(map[string]string)
	if len(values) > 200 {
		return field.Fail("That's more shortcuts than there are actions.")
	}
	for action, binding := range values {
		if !actionPattern.MatchString(action) {
			return field.Fail("One of the shortcuts is for an action that doesn't exist.")
		}
		if binding != "off" && !bindingPattern.MatchString(binding) {
			return field.Fail("The shortcut for " + action + " isn't a key or key combination.")
		}
	}

	return nil
}

func Edit(r *web.Request) *web.Response {
	return inertia.Render("Settings/Shortcuts", inertia.Props{})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Shortcuts]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Bindings == nil {
		form.Bindings = map[string]string{}
	}

	if err := preferences.Put(r, models.CurrentUser(r).ID, key, form); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Shortcuts saved.")

	return web.Back()
}

// Destroy puts every shortcut back to its default.
func Destroy(r *web.Request) *web.Response {
	if err := preferences.Forget(r, models.CurrentUser(r).ID, key); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Shortcuts back to the defaults.")

	return web.Back()
}
