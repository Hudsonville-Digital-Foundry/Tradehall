package fields

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/model"

	"tradehall/core/models"
)

// Definition is a field as pages draw it, with the choices its input offers.
type Definition struct {
	Field      `json:",inline"`
	Filterable bool     `json:"filterable"`
	Choices    []Choice `json:"choices"`
}

type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Panel is the custom fields block on a record's page.
type Panel struct {
	Entity  string       `json:"entity"`
	Action  string       `json:"action"`
	Fields  []Definition `json:"fields"`
	Values  Values       `json:"values"`
	CanEdit bool         `json:"can_edit"`
}

// ListPage is what a list page needs to show, filter, and sort by custom fields.
type ListPage struct {
	List   `json:",inline"`
	Entity string           `json:"entity"`
	Fields []Definition     `json:"fields"`
	Values map[int64]Values `json:"values"`
}

// Schema is an entity's fields with their choices: the owner's options, or the active staff for
// a user field.
func Schema(ctx context.Context, entity string) ([]Definition, error) {
	fields, err := Definitions(ctx, entity)
	if err != nil {
		return nil, err
	}

	var staff []Choice
	definitions := []Definition{}
	for _, field := range fields {
		definition := Definition{Field: field, Filterable: field.Filterable(), Choices: []Choice{}}
		switch {
		case field.Type.HasOptions():
			for _, option := range field.Options.V {
				definition.Choices = append(definition.Choices, Choice{Value: option, Label: option})
			}
		case field.Type == User:
			if staff == nil {
				if staff, err = staffChoices(ctx); err != nil {
					return nil, err
				}
			}
			definition.Choices = staff
		}
		definitions = append(definitions, definition)
	}

	return definitions, nil
}

// PanelFor is the staff panel for one record: every field, and whether user may edit them.
func PanelFor(ctx context.Context, user *models.User, entity string, recordID int64) (Panel, error) {
	panel := Panel{Entity: entity, Action: fmt.Sprintf("/custom-fields/%s/%d", entity, recordID), Values: Values{}}

	registered, ok := From(ctx).Entity(entity)
	if !ok {
		return panel, fmt.Errorf("custom fields: no entity %q is registered", entity)
	}
	if registered.EditPermission != "" {
		allowed, err := user.Can(ctx, registered.EditPermission)
		if err != nil {
			return panel, err
		}
		panel.CanEdit = allowed
	}

	var err error
	if panel.Fields, err = Schema(ctx, entity); err != nil {
		return panel, err
	}
	values, err := Load(ctx, entity, recordID)
	if err != nil {
		return panel, err
	}
	panel.Values = values[recordID]

	return panel, nil
}

// PortalPanelFor is the read-only panel a client sees: only fields marked visible to clients
// that have a value, with user choices narrowed to the people named.
func PortalPanelFor(ctx context.Context, entity string, recordID int64) (Panel, error) {
	panel := Panel{Entity: entity, Fields: []Definition{}, Values: Values{}}

	definitions, err := Schema(ctx, entity)
	if err != nil {
		return panel, err
	}
	values, err := Load(ctx, entity, recordID)
	if err != nil {
		return panel, err
	}

	for _, definition := range definitions {
		value, ok := values[recordID][definition.Key]
		if !definition.VisibleToClient || !ok {
			continue
		}
		if definition.Type == User {
			named := fmt.Sprint(value)
			if id, ok := value.(float64); ok {
				named = strconv.FormatInt(int64(id), 10)
			}
			choices := []Choice{}
			for _, choice := range definition.Choices {
				if choice.Value == named {
					choices = append(choices, choice)
				}
			}
			definition.Choices = choices
		}
		panel.Fields = append(panel.Fields, definition)
		panel.Values[definition.Key] = value
	}

	return panel, nil
}

// ListPageFor is the custom field part of a list page showing the given records.
func ListPageFor(ctx context.Context, entity string, list List, recordIDs []int64) (ListPage, error) {
	page := ListPage{List: list, Entity: entity}

	var err error
	if page.Fields, err = Schema(ctx, entity); err != nil {
		return page, err
	}
	page.Values, err = Load(ctx, entity, recordIDs...)

	return page, err
}

func staffChoices(ctx context.Context) ([]Choice, error) {
	users, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	choices := []Choice{}
	for _, user := range users {
		if user.IsServiceAccount() {
			continue
		}
		choices = append(choices, Choice{Value: strconv.FormatInt(user.ID, 10), Label: user.Name})
	}

	return choices, nil
}
