package fields

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"tradehall/core/models"
)

// Values are a record's custom field values by field key. A nil value clears the field.
type Values map[string]any

// Change is one field's value before and after a save.
type Change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// Changed is dispatched when a save changes any of a record's values.
type Changed struct {
	Entity   string
	RecordID int64
	Changes  map[string]Change
}

// Validate checks input against an entity's fields and returns the cleaned values. A complete
// input is a whole form: fields it leaves out are cleared, and required fields must be filled.
// Otherwise only the fields given change. Errors are keyed custom_fields.<key>.
func Validate(ctx context.Context, entity string, input map[string]any, complete bool) (Values, validation.Errors, error) {
	definitions, err := Definitions(ctx, entity)
	if err != nil {
		return nil, nil, err
	}

	var invalid validation.Errors
	for key := range input {
		if !slices.ContainsFunc(definitions, func(field Field) bool { return field.Key == key }) {
			invalid.Add("custom_fields."+key, fmt.Sprintf("There is no custom field %q.", key))
		}
	}

	values := Values{}
	for _, field := range definitions {
		raw, given := input[field.Key]
		if !given && !complete {
			continue
		}

		value, problem, err := clean(ctx, field, raw)
		if err != nil {
			return nil, nil, err
		}
		if problem == "" && value == nil && field.Required {
			problem = fmt.Sprintf("%s is required.", field.Label)
		}
		if problem != "" {
			invalid.Add("custom_fields."+field.Key, problem)
			continue
		}
		values[field.Key] = value
	}

	return values, invalid, nil
}

// Save stores cleaned values for a record and dispatches Changed when any of them changed.
func Save(ctx context.Context, entity string, recordID int64, values Values) error {
	changes, err := write(ctx, entity, recordID, values)
	if err != nil || len(changes) == 0 {
		return err
	}

	return event.Dispatch(ctx, Changed{Entity: entity, RecordID: recordID, Changes: changes})
}

// SaveNew stores the values of a record just created, without announcing a change: the
// record's own created event carries them.
func SaveNew(ctx context.Context, entity string, recordID int64, values Values) error {
	_, err := write(ctx, entity, recordID, values)

	return err
}

func write(ctx context.Context, entity string, recordID int64, values Values) (map[string]Change, error) {
	definitions, err := Definitions(ctx, entity)
	if err != nil {
		return nil, err
	}
	current, err := Load(ctx, entity, recordID)
	if err != nil {
		return nil, err
	}
	before := current[recordID]

	changes := map[string]Change{}
	for _, field := range definitions {
		value, given := values[field.Key]
		if !given || same(before[field.Key], value) {
			continue
		}

		if value == nil {
			_, err = model.Query[Value]().WhereEq("field_id", field.ID).WhereEq("record_id", recordID).Delete(ctx)
		} else {
			err = store(ctx, field.ID, recordID, value)
		}
		if err != nil {
			return nil, err
		}
		changes[field.Key] = Change{From: before[field.Key], To: value}
	}

	return changes, nil
}

// Load returns the values of the given records, keyed by record ID. Every record gets a map,
// empty when it has no values.
func Load(ctx context.Context, entity string, recordIDs ...int64) (map[int64]Values, error) {
	loaded := map[int64]Values{}
	for _, id := range recordIDs {
		loaded[id] = Values{}
	}
	if len(recordIDs) == 0 {
		return loaded, nil
	}

	definitions, err := Definitions(ctx, entity)
	if err != nil || len(definitions) == 0 {
		return loaded, err
	}
	keys := map[int64]string{}
	fieldIDs := []int64{}
	for _, field := range definitions {
		keys[field.ID] = field.Key
		fieldIDs = append(fieldIDs, field.ID)
	}

	rows, err := model.Query[Value]().WhereIn("field_id", fieldIDs).WhereIn("record_id", recordIDs).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		var value any
		if err := json.Unmarshal(row.Value.V, &value); err != nil {
			return nil, err
		}
		loaded[row.RecordID][keys[row.FieldID]] = value
	}

	return loaded, nil
}

// Attach adds custom_fields to every record in an event payload whose key names an entity, such
// as payload["invoice"], so scripts read them as invoice.custom_fields.lead_stage.
func Attach(ctx context.Context, payload map[string]any) error {
	for _, entity := range From(ctx).Entities() {
		record, ok := payload[entity.Key]
		if !ok || record == nil {
			continue
		}

		encoded, err := json.Marshal(record)
		if err != nil {
			return err
		}
		var object map[string]any
		if err := json.Unmarshal(encoded, &object); err != nil {
			continue
		}
		id, ok := object["id"].(float64)
		if !ok {
			continue
		}

		values, err := Load(ctx, entity.Key, int64(id))
		if err != nil {
			return err
		}
		object["custom_fields"] = values[int64(id)]
		payload[entity.Key] = object
	}

	return nil
}

func store(ctx context.Context, fieldID, recordID int64, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}

	_, _, err = model.UpdateOrCreate[Value](ctx,
		db.Values{"field_id": fieldID, "record_id": recordID},
		db.Values{"value": db.NewJSON(jsontext.Value(encoded))},
	)

	return err
}

func same(a, b any) bool {
	left, errA := json.Marshal(a)
	right, errB := json.Marshal(b)

	return errA == nil && errB == nil && bytes.Equal(left, right)
}

// Clean checks one raw value against a field that need not be stored, such as a question on an
// intake form, and returns the value to keep or a problem to show the user. A nil value with no
// problem means the field is empty.
func Clean(ctx context.Context, field Field, raw any) (any, string, error) {
	return clean(ctx, field, raw)
}

// clean turns raw input into the value stored for a field, or a problem to show the user. A nil
// value with no problem means the field is empty.
func clean(ctx context.Context, field Field, raw any) (any, string, error) {
	if empty(raw) {
		return nil, "", nil
	}

	switch field.Type {
	case Text, LongText:
		text, ok := raw.(string)
		if !ok {
			return nil, field.Label + " must be text.", nil
		}
		most := 1000
		if field.Type == LongText {
			most = 10000
		}
		if len([]rune(text)) > most {
			return nil, fmt.Sprintf("%s can't be longer than %d characters.", field.Label, most), nil
		}

		return strings.TrimSpace(text), "", nil
	case Number:
		number, ok := toNumber(raw)
		if !ok {
			return nil, field.Label + " must be a number.", nil
		}

		return number, "", nil
	case Date:
		text, _ := raw.(string)
		day, err := time.Parse(time.DateOnly, strings.TrimSpace(text))
		if err != nil {
			return nil, field.Label + " must be a date like 2026-12-31.", nil
		}

		return day.Format(time.DateOnly), "", nil
	case Select:
		choice, _ := raw.(string)
		if !slices.Contains(field.Options.V, choice) {
			return nil, fmt.Sprintf("%s must be one of: %s.", field.Label, strings.Join(field.Options.V, ", ")), nil
		}

		return choice, "", nil
	case MultiSelect:
		return cleanChoices(field, raw)
	case Checkbox:
		checked, ok := toBool(raw)
		if !ok {
			return nil, field.Label + " must be true or false.", nil
		}
		if !checked {
			return nil, "", nil
		}

		return true, "", nil
	case URL:
		text, _ := raw.(string)
		text = strings.TrimSpace(text)
		link, err := url.Parse(text)
		if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Host == "" {
			return nil, field.Label + " must be a web address starting with https://.", nil
		}

		return text, "", nil
	case User:
		return cleanUser(ctx, field, raw)
	}

	return nil, fmt.Sprintf("%s has an unknown type.", field.Label), nil
}

func cleanChoices(field Field, raw any) (any, string, error) {
	var given []any
	switch value := raw.(type) {
	case []any:
		given = value
	case []string:
		for _, choice := range value {
			given = append(given, choice)
		}
	case string:
		given = []any{value}
	default:
		return nil, field.Label + " must be a list of choices.", nil
	}

	chosen := []string{}
	for _, item := range given {
		choice, _ := item.(string)
		if choice == "" {
			continue
		}
		if !slices.Contains(field.Options.V, choice) {
			return nil, fmt.Sprintf("%s can only hold: %s.", field.Label, strings.Join(field.Options.V, ", ")), nil
		}
		if !slices.Contains(chosen, choice) {
			chosen = append(chosen, choice)
		}
	}
	if len(chosen) == 0 {
		return nil, "", nil
	}
	slices.SortFunc(chosen, func(a, b string) int {
		return slices.Index(field.Options.V, a) - slices.Index(field.Options.V, b)
	})

	return chosen, "", nil
}

func cleanUser(ctx context.Context, field Field, raw any) (any, string, error) {
	number, ok := toNumber(raw)
	if !ok || number != math.Trunc(number) {
		return nil, field.Label + " must be a staff member's ID.", nil
	}

	user, err := model.Find[models.User](ctx, int64(number))
	if db.IsNotFound(err) || (err == nil && (!user.IsStaff() || !user.IsActive() || user.IsServiceAccount())) {
		return nil, field.Label + " must be an active staff member.", nil
	}
	if err != nil {
		return nil, "", err
	}

	return user.ID, "", nil
}

func empty(raw any) bool {
	switch value := raw.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(value) == ""
	case []any:
		return len(value) == 0
	case []string:
		return len(value) == 0
	}

	return false
}

func toNumber(raw any) (float64, bool) {
	switch value := raw.(type) {
	case float64:
		return value, true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case string:
		number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return number, err == nil && !math.IsInf(number, 0) && !math.IsNaN(number)
	}

	return 0, false
}

func toBool(raw any) (bool, bool) {
	switch value := raw.(type) {
	case bool:
		return value, true
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "1", "true", "on", "yes":
			return true, true
		case "0", "false", "off", "no":
			return false, true
		}
	case float64:
		return value != 0, true
	}

	return false, false
}
