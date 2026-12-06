package customfields

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/models"
)

type FieldForm struct {
	Entity          string      `json:"entity"`
	Label           string      `json:"label"`
	Key             string      `json:"key"`
	Type            fields.Type `json:"type"`
	Options         []string    `json:"options"`
	Help            *string     `json:"help"`
	Required        bool        `json:"required"`
	ShowInList      bool        `json:"show_in_list"`
	VisibleToClient bool        `json:"visible_to_client"`
}

func (f *FieldForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(100)),
		rule.Field(&f.Key, rule.Regex(`^[a-z][a-z0-9_]*$`), rule.Max(50)),
		rule.Field(&f.Type, rule.Required, rule.In(fields.Types...)),
		rule.Field(&f.Options,
			rule.When(f.Type.HasOptions(), rule.Required),
			rule.Max(100),
			rule.Each(rule.Required, rule.Max(100), rule.Distinct),
		),
		rule.Field(&f.Help, rule.Max(500)),
	)
}

type ListQuery struct {
	Entity string `json:"entity"`
}

type entitySummary struct {
	fields.Entity
	Fields []fields.Field `json:"fields"`
}

func Index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.CustomFields); err != nil {
		return web.Fail(err)
	}

	query, err := r.Query[ListQuery]()
	if err != nil {
		return web.Fail(err)
	}

	entities := []entitySummary{}
	for _, entity := range fields.From(r).Entities() {
		definitions, err := fields.Definitions(r, entity.Key)
		if err != nil {
			return web.Fail(err)
		}
		entities = append(entities, entitySummary{Entity: entity, Fields: definitions})
	}

	current := query.Entity
	if !slices.ContainsFunc(entities, func(entity entitySummary) bool { return entity.Key == current }) {
		current = "client"
	}

	return inertia.Render("Settings/CustomFields", inertia.Props{
		"entities": entities,
		"entity":   current,
		"types":    fields.Types,
	})
}

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.CustomFields); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[FieldForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, ok := fields.From(r).Entity(form.Entity); !ok {
		return web.Invalid("entity", "Choose a kind of record.")
	}

	key := form.Key
	if key == "" {
		key = keyFrom(form.Label)
	}
	taken, err := model.Query[fields.Field]().WhereEq("entity", form.Entity).WhereEq("key", key).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("key", fmt.Sprintf("Another field already uses the key %s. Pick another key or label.", key))
	}

	count, err := model.Query[fields.Field]().WhereEq("entity", form.Entity).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	field := fields.Field{Entity: form.Entity, Key: key, Type: form.Type, Position: int(count) + 1}
	fill(&field, form)
	if err := model.Create(r, &field); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/custom-fields?entity="+form.Entity).With("status", field.Label+" added.")
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.CustomFields); err != nil {
		return web.Fail(err)
	}

	field, err := model.FromRoute[fields.Field](r, "field")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[FieldForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Type != field.Type {
		return web.Invalid("type", "A field's type can't change once it's made. Add a new field instead.")
	}

	changed := field
	fill(&changed, form)
	err = model.Update(r, &field, db.Values{
		"label": changed.Label, "options": changed.Options, "help": changed.Help, "required": changed.Required,
		"show_in_list": changed.ShowInList, "visible_to_client": changed.VisibleToClient,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/custom-fields?entity="+field.Entity).With("status", field.Label+" saved.")
}

func Destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.CustomFields); err != nil {
		return web.Fail(err)
	}

	field, err := model.FromRoute[fields.Field](r, "field")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &field); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/custom-fields?entity="+field.Entity).
		With("status", field.Label+" and its values were removed.").
		WithStatus(http.StatusSeeOther)
}

func fill(field *fields.Field, form FieldForm) {
	field.Label = strings.TrimSpace(form.Label)
	field.Options = db.NewJSON([]string{})
	if field.Type.HasOptions() {
		options := []string{}
		for _, option := range form.Options {
			options = append(options, strings.TrimSpace(option))
		}
		field.Options = db.NewJSON(options)
	}
	field.Help = nil
	if form.Help != nil && strings.TrimSpace(*form.Help) != "" {
		help := strings.TrimSpace(*form.Help)
		field.Help = &help
	}
	field.Required = form.Required
	field.ShowInList = form.ShowInList
	field.VisibleToClient = form.VisibleToClient
}

var notKeyCharacters = regexp.MustCompile(`[^a-z0-9]+`)

// keyFrom makes a field key from its label, such as lead_stage from "Lead stage".
func keyFrom(label string) string {
	key := strings.Trim(notKeyCharacters.ReplaceAllString(strings.ToLower(label), "_"), "_")
	if key == "" || key[0] < 'a' || key[0] > 'z' {
		key = "field_" + key
	}

	return strings.TrimSuffix(key[:min(len(key), 50)], "_")
}
