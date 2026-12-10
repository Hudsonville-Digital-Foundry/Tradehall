// Package integrations is Settings > Integrations: a card per outside service, where the owner
// pastes a key, Tradehall checks it and sets up the service's webhooks, and every change is logged.
package integrations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/integrations"
	"tradehall/core/models"
)

// Card is an integration with what the page shows about it now.
type Card struct {
	integrations.Integration
	Status integrations.Status `json:"status"`
	// Error is why the status couldn't be read, such as a saved key that no longer decrypts.
	Error string               `json:"error"`
	Log   []integrations.Entry `json:"log"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Integrations); err != nil {
		return web.Fail(err)
	}
	available, err := core.RegistryFrom(r).IntegrationsFor(r, user)
	if err != nil {
		return web.Fail(err)
	}

	keys := make([]string, len(available))
	for i, integration := range available {
		keys[i] = integration.Key
	}
	logs, err := integrations.Recent(r, keys, 5)
	if err != nil {
		return web.Fail(err)
	}

	cards := make([]Card, len(available))
	for i, integration := range available {
		cards[i] = Card{Integration: integration, Log: logs[integration.Key]}
		if cards[i].Log == nil {
			cards[i].Log = []integrations.Entry{}
		}
		status, err := integration.Status(r)
		if err != nil {
			slog.WarnContext(r, "couldn't read an integration's status", "integration", integration.Key, "error", err)
			cards[i].Error = err.Error()
		}
		if status.Values == nil {
			status.Values = integrations.Values{}
		}
		if status.Saved == nil {
			status.Saved = map[string]bool{}
		}
		if status.Facts == nil {
			status.Facts = []integrations.Fact{}
		}
		cards[i].Status = status
	}

	return inertia.Render("Settings/Integrations", inertia.Props{"integrations": cards})
}

// Form is a card's fields. Secret fields left empty keep the saved value. Values are pointers
// because an empty field arrives as null.
type Form struct {
	Values map[string]*string `json:"values"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Values, rule.Func(func(_ context.Context, field validation.Field) error {
		values, _ := field.Value.(map[string]*string)
		if len(values) > 20 {
			return errors.New("Too many values.")
		}
		for _, value := range values {
			// A pasted key file, such as a Google service account's, runs to about 2.4 KB.
			if value != nil && len(*value) > 8000 {
				return errors.New("A value is too long.")
			}
		}
		return nil
	})))
}

// Update connects the service, or saves changed values for one already connected.
func Update(r *web.Request) *web.Response {
	integration, res := Find(r)
	if res != nil {
		return res
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	values := integrations.Values{}
	for _, field := range integration.Fields {
		if value := form.Values[field.Key]; value != nil {
			values[field.Key] = *value
		}
	}

	if integration.Connect == nil {
		return web.Abort(http.StatusNotFound)
	}
	message, err := integration.Connect(r, values)
	if res := Logged(r, integration, integrations.Connected, message, err); res != nil {
		return res
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/settings/integrations")
}

func Destroy(r *web.Request) *web.Response {
	integration, res := Find(r)
	if res != nil {
		return res
	}

	if integration.Disconnect == nil {
		return web.Abort(http.StatusNotFound)
	}
	message, err := integration.Disconnect(r)
	if res := Logged(r, integration, integrations.Disconnected, message, err); res != nil {
		return res
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/settings/integrations")
}

// Find returns the integration the URL names, after checking the user may change it.
func Find(r *web.Request) (integrations.Integration, *web.Response) {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Integrations); err != nil {
		return integrations.Integration{}, web.Fail(err)
	}
	available, err := core.RegistryFrom(r).IntegrationsFor(r, user)
	if err != nil {
		return integrations.Integration{}, web.Fail(err)
	}
	for _, integration := range available {
		if integration.Key == r.PathValue("integration") {
			return integration, nil
		}
	}

	return integrations.Integration{}, web.Abort(http.StatusNotFound)
}

// Logged writes what happened to the log and, when it failed, answers with the error under the
// card's key, or under one of its fields, so the page shows it on the card.
func Logged(r *web.Request, integration integrations.Integration, action, message string, err error) *web.Response {
	user := models.CurrentUser(r)
	if logErr := integrations.Log(r, integration.Key, action, &user.ID, message, err); logErr != nil {
		return web.Fail(logErr)
	}
	if err == nil {
		if action == integrations.Tested {
			return nil
		}
		verb := map[string]string{integrations.Connected: "Connected", integrations.Disconnected: "Disconnected"}[action]
		if logErr := audit.Record(r, audit.Change{
			Action: "integration." + action, Summary: verb + " " + integration.Name,
			Subject: "integration", Details: map[string]any{"integration": integration.Key},
		}); logErr != nil {
			return web.Fail(logErr)
		}

		return nil
	}

	var invalid validation.Errors
	var field *integrations.FieldError
	switch {
	case errors.As(err, &field):
		invalid.Add(integration.Key+"."+field.Field, field.Message)
	case errors.Is(err, integrations.ErrFromEnv):
		invalid.Add(integration.Key, fmt.Sprintf("The environment sets %s, so this can't be changed here.", integration.EnvVar))
	default:
		invalid.Add(integration.Key, err.Error())
	}

	return web.Fail(&web.InputError{Fields: invalid})
}
