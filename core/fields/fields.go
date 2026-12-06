// Package fields lets the owner add custom fields to record types, such as a lead stage on
// clients or a site address on tickets.
//
// Core and each module declare the record types that take fields as Entities, through the
// Module interface's CustomFields method. Core owns the definitions and the stored values, so a
// module adds no columns of its own: it shows the panel on its record pages, applies list filters
// and sorting with Apply, and calls Forget when it deletes a record.
package fields

import (
	"context"
	"encoding/json/jsontext"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Type string

const (
	Text        Type = "text"
	LongText    Type = "long_text"
	Number      Type = "number"
	Date        Type = "date"
	Select      Type = "select"
	MultiSelect Type = "multi_select"
	Checkbox    Type = "checkbox"
	URL         Type = "url"
	User        Type = "user"
)

// Types are every field type, in the order the settings page offers them.
var Types = []Type{Text, LongText, Number, Date, Select, MultiSelect, Checkbox, URL, User}

// HasOptions reports whether the owner lists the type's choices.
func (t Type) HasOptions() bool {
	return t == Select || t == MultiSelect
}

// Entity is a record type that takes custom fields.
type Entity struct {
	// Key names the record in event payloads and tool input, such as "invoice". It is also the
	// key of the record in the module's catalog payloads, which is how automations find it.
	Key string `json:"key"`
	// Label is the plural, for settings: "Invoices".
	Label  string `json:"label"`
	Module string `json:"module"`
	// Table is the record's table, which list filters and sorting join against.
	Table string `json:"-"`
	// ViewPermission and EditPermission are who reads the values and who changes them.
	ViewPermission string `json:"-"`
	EditPermission string `json:"-"`
	// Portal says the module shows fields marked visible to clients on its portal pages.
	Portal bool `json:"portal"`
	// Find loads a record by ID for the change event and the edit endpoint. A missing record
	// returns an error db.IsNotFound recognises.
	Find func(ctx context.Context, id int64) (Record, error) `json:"-"`
}

// Record is a record found by an Entity, JSON-ready, with the client it belongs to.
type Record struct {
	Data     any
	ClientID *int64
}

// FindModel builds an Entity's Find for a model, given how to read its client.
func FindModel[T any](clientOf func(T) *int64) func(context.Context, int64) (Record, error) {
	return func(ctx context.Context, id int64) (Record, error) {
		found, err := model.Find[T](ctx, id)
		if err != nil {
			return Record{}, err
		}

		return Record{Data: found, ClientID: clientOf(found)}, nil
	}
}

// Field is one custom field the owner defined.
type Field struct {
	ID     int64  `json:"id"`
	Entity string `json:"entity"`
	// Key never changes after the field is made, because scripts and agents read values by it.
	Key     string            `json:"key"`
	Label   string            `json:"label"`
	Type    Type              `json:"type"`
	Options db.JSON[[]string] `json:"options"`
	Help    *string           `json:"help"`
	// Required fields must be filled whenever the record's fields are saved from a form.
	Required        bool      `json:"required" db:",default"`
	ShowInList      bool      `json:"show_in_list" db:",default"`
	VisibleToClient bool      `json:"visible_to_client" db:",default"`
	Position        int       `json:"position" db:",default"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (Field) TableName() string { return "custom_fields" }

// Value is one record's value for one field.
type Value struct {
	ID        int64                   `json:"id"`
	FieldID   int64                   `json:"field_id"`
	RecordID  int64                   `json:"record_id"`
	Value     db.JSON[jsontext.Value] `json:"value"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Value) TableName() string { return "custom_field_values" }

// Registry is every record type that takes custom fields.
type Registry struct {
	entities []Entity
}

func NewRegistry(entities []Entity) *Registry {
	return &Registry{entities: entities}
}

// From returns the registry of the application ctx carries.
func From(ctx context.Context) *Registry {
	return laravel.ServicesOf[*Registry](ctx)
}

func (r *Registry) Entities() []Entity {
	return r.entities
}

func (r *Registry) Entity(key string) (Entity, bool) {
	i := slices.IndexFunc(r.entities, func(entity Entity) bool { return entity.Key == key })
	if i < 0 {
		return Entity{}, false
	}

	return r.entities[i], true
}

// Definitions are an entity's fields in the order the owner set.
func Definitions(ctx context.Context, entity string) ([]Field, error) {
	return model.Query[Field]().WhereEq("entity", entity).OrderBy("position").OrderBy("id").Get(ctx)
}

// Forget removes a deleted record's values.
func Forget(ctx context.Context, entity string, recordID int64) error {
	_, err := model.Query[Value]().
		WhereEq("record_id", recordID).
		WhereRaw("field_id in (select id from custom_fields where entity = ?)", entity).
		Delete(ctx)

	return err
}
