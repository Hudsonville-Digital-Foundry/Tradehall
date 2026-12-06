package fields

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// List is a list page's custom field filters and sort, read from its query string:
// field[lead_stage]=Won filters, and sort=field.lead_stage&direction=desc sorts.
type List struct {
	Filters   map[string]string `json:"filters"`
	Sort      string            `json:"sort"`
	Direction string            `json:"direction"`
}

// ListFrom reads a list's custom field filters and sort from a query string.
func ListFrom(query url.Values) List {
	list := List{Filters: map[string]string{}, Direction: "asc"}
	for name, values := range query {
		key, ok := strings.CutPrefix(name, "field[")
		if !ok || !strings.HasSuffix(key, "]") || len(values) == 0 || strings.TrimSpace(values[0]) == "" {
			continue
		}
		list.Filters[strings.TrimSuffix(key, "]")] = strings.TrimSpace(values[0])
	}
	if sort, ok := strings.CutPrefix(query.Get("sort"), "field."); ok {
		list.Sort = sort
	}
	if query.Get("direction") == "desc" {
		list.Direction = "desc"
	}

	return list
}

// Apply narrows and orders a query of an entity's records by the list's custom fields. Call it
// before the query's own OrderBy, which then breaks ties. Filters on unknown fields are ignored.
func Apply[T any](ctx context.Context, query *model.Builder[T], entity string, list List) (*model.Builder[T], error) {
	registered, ok := From(ctx).Entity(entity)
	if !ok {
		return query, nil
	}
	definitions, err := Definitions(ctx, entity)
	if err != nil {
		return nil, err
	}

	sqlite := db.From(ctx).Dialect() == db.SQLite
	for _, field := range definitions {
		if term, ok := list.Filters[field.Key]; ok {
			if sqlite {
				query = filterSQLite(query, registered.Table, field, term)
			} else {
				query = filter(query, registered.Table, field, term)
			}
		}
	}

	i := slices.IndexFunc(definitions, func(field Field) bool { return field.Key == list.Sort })
	if i >= 0 {
		direction := "asc"
		if list.Direction == "desc" {
			direction = "desc"
		}
		query = query.OrderByRaw(sortExpression(registered.Table, definitions[i], sqlite)+" "+direction+" nulls last", definitions[i].ID)
	}

	return query, nil
}

// Filterable reports whether lists can filter by the field.
func (f Field) Filterable() bool {
	return f.Type != Number && f.Type != Date
}

func filter[T any](query *model.Builder[T], table string, field Field, term string) *model.Builder[T] {
	match := "exists (select 1 from custom_field_values cfv where cfv.field_id = ? and cfv.record_id = " + table + ".id and "

	switch field.Type {
	case Text, LongText, URL:
		return query.WhereRaw(match+"cfv.value #>> '{}' ilike ?)", field.ID, "%"+escapeLike(term)+"%")
	case Select:
		return query.WhereRaw(match+"cfv.value = to_jsonb(?::text))", field.ID, term)
	case MultiSelect:
		return query.WhereRaw(match+"cfv.value @> jsonb_build_array(?::text))", field.ID, term)
	case Checkbox:
		if checked, ok := toBool(term); ok && !checked {
			return query.WhereRaw("not "+match+"cfv.value = 'true'::jsonb)", field.ID)
		}

		return query.WhereRaw(match+"cfv.value = 'true'::jsonb)", field.ID)
	case User:
		id, err := strconv.ParseInt(term, 10, 64)
		if err != nil {
			return query
		}

		return query.WhereRaw(match+"cfv.value = to_jsonb(?::bigint))", field.ID, id)
	}

	return query
}

// filterSQLite is filter for SQLite, which keeps JSON as text: ->> '$' reads the value as a
// string, number, or 0/1 for a boolean, and json_each walks a multi-select's array.
func filterSQLite[T any](query *model.Builder[T], table string, field Field, term string) *model.Builder[T] {
	match := "exists (select 1 from custom_field_values cfv where cfv.field_id = ? and cfv.record_id = " + table + ".id and "

	switch field.Type {
	case Text, LongText, URL:
		return query.WhereRaw(match+"cfv.value ->> '$' like ? escape '\\')", field.ID, "%"+escapeLike(term)+"%")
	case Select:
		return query.WhereRaw(match+"cfv.value ->> '$' = ?)", field.ID, term)
	case MultiSelect:
		return query.WhereRaw(match+"exists (select 1 from json_each(cfv.value) item where item.value = ?))", field.ID, term)
	case Checkbox:
		if checked, ok := toBool(term); ok && !checked {
			return query.WhereRaw("not "+match+"cfv.value ->> '$' = 1)", field.ID)
		}

		return query.WhereRaw(match+"cfv.value ->> '$' = 1)", field.ID)
	case User:
		id, err := strconv.ParseInt(term, 10, 64)
		if err != nil {
			return query
		}

		return query.WhereRaw(match+"cfv.value ->> '$' = ?)", field.ID, id)
	}

	return query
}

func sortExpression(table string, field Field, sqlite bool) string {
	value := "cfv.value"
	userID := "(cfv.value #>> '{}')::bigint"
	if sqlite {
		value = "cfv.value ->> '$'"
		userID = value
	}

	if field.Type == User {
		return "(select u.name from custom_field_values cfv join users u on u.id = " + userID + " " +
			"where cfv.field_id = ? and cfv.record_id = " + table + ".id)"
	}

	return "(select " + value + " from custom_field_values cfv where cfv.field_id = ? and cfv.record_id = " + table + ".id)"
}

func escapeLike(term string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(term)
}

// IDs are the IDs of a page of records, for ListPageFor.
func IDs[T any](records []T, id func(T) int64) []int64 {
	ids := make([]int64, 0, len(records))
	for _, record := range records {
		ids = append(ids, id(record))
	}

	return ids
}
