package core

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/validation"

	"tradehall/core/fields"
	"tradehall/core/tools"
)

// fieldTools let agents and MCP clients read and fill the owner's custom fields on any record
// type, so a module's records take fields without tools of their own.
func fieldTools() []tools.Tool {
	record := map[string]any{
		"record_type": map[string]any{"type": "string", "description": "The kind of record, such as client, invoice, or ticket. custom_fields_list names them."},
		"record_id":   map[string]any{"type": "integer"},
	}

	return []tools.Tool{
		{
			Name: "custom_fields_list", Module: "core", Title: "List custom fields",
			Description: "The custom fields the business added to each kind of record (clients, invoices, tickets, " +
				"and others): each field's key, label, type, and the choices a select field allows. Read this " +
				"before setting values.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"record_type": map[string]any{"type": "string", "description": "Only this kind of record."}},
			},
			Effect: tools.Read,
			Run:    listFields,
		},
		{
			Name: "custom_fields_get", Module: "core", Title: "Get a record's custom fields",
			Description: "A record's custom field values, keyed by field key.",
			Schema:      map[string]any{"type": "object", "properties": record, "required": []string{"record_type", "record_id"}},
			Effect:      tools.Read,
			Run:         getFieldValues,
		},
		{
			Name: "custom_fields_set", Module: "core", Title: "Set custom fields",
			Description: "Set custom field values on a record. Only the fields in values change; send null or an " +
				"empty string to clear one. Values by type: text, long_text, and url are strings; number is a " +
				"number; date is 2026-12-31; select is one of its choices; multi_select is a list of them; " +
				"checkbox is true or false; user is a staff member's user ID.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"record_type": record["record_type"],
					"record_id":   record["record_id"],
					"values":      map[string]any{"type": "object", "description": "Field keys to their new values."},
				},
				"required": []string{"record_type", "record_id", "values"},
			},
			Effect: tools.Write,
			Run:    setFieldValues,
		},
	}
}

type fieldsFilter struct {
	RecordType string `json:"record_type"`
}

func listFields(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[fieldsFilter](call)
	if err != nil {
		return nil, err
	}

	types := []map[string]any{}
	for _, entity := range fields.From(ctx).Entities() {
		if input.RecordType != "" && input.RecordType != entity.Key {
			continue
		}
		if allowed, err := call.User.Can(ctx, entity.ViewPermission); err != nil || !allowed {
			if err != nil {
				return nil, err
			}
			continue
		}

		definitions, err := fields.Definitions(ctx, entity.Key)
		if err != nil {
			return nil, err
		}
		described := []map[string]any{}
		for _, field := range definitions {
			described = append(described, map[string]any{
				"key": field.Key, "label": field.Label, "type": field.Type, "options": field.Options.V,
				"required": field.Required, "help": field.Help, "visible_to_client": field.VisibleToClient,
			})
		}
		types = append(types, map[string]any{"record_type": entity.Key, "label": entity.Label, "fields": described})
	}

	return map[string]any{"record_types": types}, nil
}

type fieldRecord struct {
	RecordType string         `json:"record_type"`
	RecordID   int64          `json:"record_id"`
	Values     map[string]any `json:"values"`
}

func getFieldValues(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[fieldRecord](call)
	if err != nil {
		return nil, err
	}
	entity, err := fieldEntity(ctx, call, input, false)
	if err != nil {
		return nil, err
	}

	values, err := fields.Load(ctx, entity.Key, input.RecordID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"record_type": entity.Key, "record_id": input.RecordID, "custom_fields": values[input.RecordID]}, nil
}

func setFieldValues(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[fieldRecord](call)
	if err != nil {
		return nil, err
	}
	entity, err := fieldEntity(ctx, call, input, true)
	if err != nil {
		return nil, err
	}

	values, invalid, err := fields.Validate(ctx, entity.Key, input.Values, false)
	if err != nil {
		return nil, err
	}
	if len(invalid) > 0 {
		return nil, tools.InvalidInput(problems(invalid))
	}
	if err := fields.Save(ctx, entity.Key, input.RecordID, values); err != nil {
		return nil, err
	}

	saved, err := fields.Load(ctx, entity.Key, input.RecordID)
	if err != nil {
		return nil, err
	}

	return map[string]any{"record_type": entity.Key, "record_id": input.RecordID, "custom_fields": saved[input.RecordID]}, nil
}

// fieldEntity finds the record a field tool names and checks the caller may read, or change, it.
func fieldEntity(ctx context.Context, call tools.Invocation, input fieldRecord, change bool) (fields.Entity, error) {
	entity, ok := fields.From(ctx).Entity(input.RecordType)
	if !ok {
		return entity, tools.InvalidInput(fmt.Sprintf("record_type must be one of: %s.", strings.Join(entityKeys(ctx), ", ")))
	}

	permission := entity.ViewPermission
	if change {
		permission = entity.EditPermission
	}
	allowed, err := call.User.Can(ctx, permission)
	if err != nil {
		return entity, err
	}
	if !allowed {
		return entity, tools.Denied(fmt.Sprintf("%s doesn't have permission to do that to a %s.", call.User.Name, entity.Key))
	}

	if _, err := entity.Find(ctx, input.RecordID); db.IsNotFound(err) {
		return entity, tools.NotFound(entity.Key)
	} else if err != nil {
		return entity, err
	}

	return entity, nil
}

func entityKeys(ctx context.Context) []string {
	keys := []string{}
	for _, entity := range fields.From(ctx).Entities() {
		keys = append(keys, entity.Key)
	}

	return keys
}

func problems(invalid validation.Errors) string {
	messages := []string{}
	for _, messagesOf := range invalid.All() {
		messages = append(messages, messagesOf...)
	}

	return strings.Join(messages, " ")
}
