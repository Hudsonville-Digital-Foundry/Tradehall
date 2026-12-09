package access

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/models"
)

// Condition operators.
const (
	Eq      = "eq"
	Ne      = "ne"
	In      = "in"
	NotIn   = "not_in"
	Lt      = "lt"
	Le      = "le"
	Gt      = "gt"
	Ge      = "ge"
	Null    = "null"
	NotNull = "not_null"
)

// Attribute prefixes. A condition's attribute reads the record being checked (record.client_id),
// the person checking (subject.client_id), or the request (env.impersonating). A value that starts
// with $ reads one too, such as $subject.id.
const (
	recordPrefix  = "record."
	subjectPrefix = "subject."
	envPrefix     = "env."
)

// Record is what a check knows about one record: its attributes by name, such as client_id.
type Record map[string]any

// Resource is a kind of record a module's permissions guard, with the attributes conditions may
// test and the column each reads in a query.
type Resource struct {
	Type    string
	Columns map[string]string
}

// Allows says whether the user may use the permission on the record: an allow grant whose
// conditions all hold, and no deny grant whose conditions all hold.
func Allows(ctx context.Context, user *models.User, permission string, record Record) (bool, error) {
	grants, err := models.GrantsOf(ctx, user)
	if err != nil {
		return false, err
	}
	subject, err := subjectOf(ctx, user)
	if err != nil {
		return false, err
	}

	allowed := false
	for _, grant := range grants {
		if !grant.Covers(permission) {
			continue
		}
		holds := allHold(ctx, grant.Conditions, subject, record)
		if grant.Effect == models.Deny && holds {
			return false, nil
		}
		if grant.Effect != models.Deny && holds {
			allowed = true
		}
	}

	return allowed, nil
}

// AuthorizeRecord fails with a 404 unless the user may use the permission on the record, so a
// record outside someone's grants looks the same as one that doesn't exist.
func AuthorizeRecord(ctx context.Context, user *models.User, permission string, record Record) error {
	allowed, err := Allows(ctx, user, permission, record)
	if err != nil {
		return err
	}
	if !allowed {
		return &web.Error{Status: http.StatusNotFound}
	}

	return nil
}

// Scope narrows a query to the records the user may use the permission on, with the same rules as
// Allows. A condition on an attribute the resource doesn't map to a column fails closed: an allow
// grant with one matches nothing, and a deny grant with one hides everything.
func Scope[T any](ctx context.Context, user *models.User, permission string, resource Resource) (func(*model.Builder[T]) *model.Builder[T], error) {
	grants, err := models.GrantsOf(ctx, user)
	if err != nil {
		return nil, err
	}
	subject, err := subjectOf(ctx, user)
	if err != nil {
		return nil, err
	}

	var allows, denies [][]models.Condition
	for _, grant := range grants {
		if !grant.Covers(permission) {
			continue
		}
		recordConditions, rest := splitConditions(grant.Conditions)
		if !allHold(ctx, rest, subject, nil) {
			continue
		}
		if !mapped(resource, recordConditions) {
			if grant.Effect == models.Deny {
				return nothing[T], nil
			}
			continue
		}
		if grant.Effect == models.Deny {
			if len(recordConditions) == 0 {
				return nothing[T], nil
			}
			denies = append(denies, recordConditions)
		} else {
			allows = append(allows, recordConditions)
		}
	}

	if len(allows) == 0 {
		return nothing[T], nil
	}

	return func(q *model.Builder[T]) *model.Builder[T] {
		if !slices.ContainsFunc(allows, func(c []models.Condition) bool { return len(c) == 0 }) {
			q = q.WhereGroup(func(some *model.Builder[T]) *model.Builder[T] {
				for _, conditions := range allows {
					some = some.OrWhereGroup(func(all *model.Builder[T]) *model.Builder[T] {
						for _, c := range conditions {
							all = where(ctx, all, resource, c, subject, false)
						}
						return all
					})
				}
				return some
			})
		}
		for _, conditions := range denies {
			q = q.WhereGroup(func(none *model.Builder[T]) *model.Builder[T] {
				for _, c := range conditions {
					none = none.OrWhereGroup(func(one *model.Builder[T]) *model.Builder[T] {
						return where(ctx, one, resource, c, subject, true)
					})
				}
				return none
			})
		}
		return q
	}, nil
}

func nothing[T any](q *model.Builder[T]) *model.Builder[T] {
	return q.WhereRaw("1 = 0")
}

// subject is what conditions can read about the person checking.
type subject map[string]any

func subjectOf(ctx context.Context, user *models.User) (subject, error) {
	s := subject{"id": user.ID, "is_staff": user.IsStaff(), "client_id": nil}
	if user.ClientID != nil {
		s["client_id"] = *user.ClientID
	}
	assigned, err := models.AssignedClientIDs(ctx, user)
	if err != nil {
		return nil, err
	}
	s["assigned_client_ids"] = assigned
	flags, err := models.ContactFlagsOf(ctx, user)
	if err != nil {
		return nil, err
	}
	s["is_billing"], s["is_primary"] = flags.Billing, flags.Primary
	family, err := models.ClientFamilyIDs(ctx, user)
	if err != nil {
		return nil, err
	}
	s["client_ids"] = family

	return s, nil
}

type envKey struct{}

// WithEnv records a fact about the request, such as impersonating, that conditions read as
// env.<key>.
func WithEnv(ctx context.Context, key string, value any) context.Context {
	env := map[string]any{}
	if current, ok := ctx.Value(envKey{}).(map[string]any); ok {
		for k, v := range current {
			env[k] = v
		}
	}
	env[key] = value

	return context.WithValue(ctx, envKey{}, env)
}

func envOf(ctx context.Context) map[string]any {
	env, _ := ctx.Value(envKey{}).(map[string]any)

	return env
}

func splitConditions(conditions []models.Condition) (record, rest []models.Condition) {
	for _, c := range conditions {
		if strings.HasPrefix(c.Attribute, recordPrefix) {
			record = append(record, c)
		} else {
			rest = append(rest, c)
		}
	}

	return record, rest
}

func mapped(resource Resource, conditions []models.Condition) bool {
	for _, c := range conditions {
		if _, ok := resource.Columns[strings.TrimPrefix(c.Attribute, recordPrefix)]; !ok {
			return false
		}
	}

	return true
}

// allHold evaluates conditions in Go. A record condition with no record to read, or an attribute it
// doesn't know, doesn't hold.
func allHold(ctx context.Context, conditions []models.Condition, s subject, record Record) bool {
	for _, c := range conditions {
		left, ok := read(ctx, c.Attribute, s, record)
		if !ok || !compare(left, c.Op, resolve(ctx, c.Value, s, record)) {
			return false
		}
	}

	return true
}

func read(ctx context.Context, attribute string, s subject, record Record) (any, bool) {
	switch {
	case strings.HasPrefix(attribute, recordPrefix):
		if record == nil {
			return nil, false
		}
		value, ok := record[strings.TrimPrefix(attribute, recordPrefix)]
		return plain(value), ok
	case strings.HasPrefix(attribute, subjectPrefix):
		value, ok := s[strings.TrimPrefix(attribute, subjectPrefix)]
		return value, ok
	case strings.HasPrefix(attribute, envPrefix):
		return envOf(ctx)[strings.TrimPrefix(attribute, envPrefix)], true
	}

	return nil, false
}

// plain reads through a pointer, so a record built from a nullable column such as *int64 compares
// by its value, and a nil one counts as null.
func plain(value any) any {
	v := reflect.ValueOf(value)
	if v.Kind() != reflect.Pointer {
		return value
	}
	if v.IsNil() {
		return nil
	}

	return v.Elem().Interface()
}

// resolve reads a $reference in a condition's value, and leaves anything else as it is.
func resolve(ctx context.Context, value any, s subject, record Record) any {
	text, ok := value.(string)
	if !ok || !strings.HasPrefix(text, "$") {
		return value
	}
	resolved, _ := read(ctx, strings.TrimPrefix(text, "$"), s, record)

	return resolved
}

func compare(left any, op string, right any) bool {
	switch op {
	case Null:
		return isNil(left)
	case NotNull:
		return !isNil(left)
	case Eq:
		return !isNil(left) && same(left, right)
	case Ne:
		return !same(left, right)
	case In, NotIn:
		found := slices.ContainsFunc(list(right), func(item any) bool { return same(left, item) })
		return found == (op == In) && (op == NotIn || !isNil(left))
	case Lt, Le, Gt, Ge:
		l, lok := number(left)
		r, rok := number(right)
		if !lok || !rok {
			return false
		}
		switch op {
		case Lt:
			return l < r
		case Le:
			return l <= r
		case Gt:
			return l > r
		}
		return l >= r
	}

	return false
}

func isNil(value any) bool {
	return value == nil
}

// same compares numbers as numbers and everything else as text, since values from JSON and from
// the database arrive as different types.
func same(a, b any) bool {
	if isNil(a) || isNil(b) {
		return isNil(a) && isNil(b)
	}
	if x, ok := number(a); ok {
		if y, ok := number(b); ok {
			return x == y
		}
	}

	return fmt.Sprint(a) == fmt.Sprint(b)
}

func number(value any) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case bool, nil:
		return 0, false
	}
	f, err := strconv.ParseFloat(fmt.Sprint(value), 64)

	return f, err == nil && !math.IsNaN(f)
}

func list(value any) []any {
	switch v := value.(type) {
	case []any:
		return v
	case []int64:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = item
		}
		return out
	case []string:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = item
		}
		return out
	}

	return []any{value}
}

// where adds one record condition to a query, or its opposite when negate is set.
func where[T any](ctx context.Context, q *model.Builder[T], resource Resource, c models.Condition, s subject, negate bool) *model.Builder[T] {
	column := resource.Columns[strings.TrimPrefix(c.Attribute, recordPrefix)]
	value := resolve(ctx, c.Value, s, nil)
	op := c.Op
	if negate {
		op = opposite[op]
	}

	switch op {
	case Eq:
		if isNil(value) {
			return q.WhereRaw("1 = 0")
		}
		return q.WhereEq(column, value)
	case Ne:
		return q.WhereDistinctFrom(column, value)
	case In:
		return q.WhereIn(column, list(value))
	case NotIn:
		return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] {
			return g.WhereNull(column).OrWhereGroup(func(h *model.Builder[T]) *model.Builder[T] {
				return h.WhereNotIn(column, list(value))
			})
		})
	case Lt:
		return q.WhereLt(column, value)
	case Le:
		return q.WhereLe(column, value)
	case Gt:
		return q.WhereGt(column, value)
	case Ge:
		return q.WhereGe(column, value)
	case Null:
		return q.WhereNull(column)
	case NotNull:
		return q.WhereNotNull(column)
	case notLt:
		return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] { return g.WhereNull(column).OrWhereGe(column, value) })
	case notLe:
		return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] { return g.WhereNull(column).OrWhereGt(column, value) })
	case notGt:
		return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] { return g.WhereNull(column).OrWhereLe(column, value) })
	case notGe:
		return q.WhereGroup(func(g *model.Builder[T]) *model.Builder[T] { return g.WhereNull(column).OrWhereLt(column, value) })
	case notEq:
		return q.WhereDistinctFrom(column, value)
	}

	return q.WhereRaw("1 = 0")
}

// The opposites of comparisons hold for NULL too: a record with no amount isn't under the limit.
const (
	notEq = "not_eq"
	notLt = "not_lt"
	notLe = "not_le"
	notGt = "not_gt"
	notGe = "not_ge"
)

var opposite = map[string]string{
	Eq: notEq, Ne: Eq, In: NotIn, NotIn: In, Lt: notLt, Le: notLe, Gt: notGt, Ge: notGe,
	Null: NotNull, NotNull: Null,
}
