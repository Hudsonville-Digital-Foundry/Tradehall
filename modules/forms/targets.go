package forms

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/db"

	"tradehall/core"
)

// Target is a kind of record a request can be attached to, which another module offers through
// FormTargets. Answers can fill the record's own fields, and a submission can create one.
type Target struct {
	// Kind names the record, matching its custom fields entity, such as "project".
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Fields are the record's own fields answers can fill.
	Fields []TargetField `json:"fields"`
	// Choices lists a client's records a request can be attached to.
	Choices func(ctx context.Context, clientID int64) ([]Choice, error) `json:"-"`
	// Find describes one record. A missing record returns an error db.IsNotFound recognises.
	Find func(ctx context.Context, id int64) (Record, error) `json:"-"`
	// Apply writes answers mapped to the record's own fields, keyed by TargetField.Key. It runs
	// in the submission's transaction.
	Apply func(ctx context.Context, id int64, values map[string]any) error `json:"-"`
	// Create, when set, makes a record for a submission of a form that creates this kind. values
	// are the answers mapped to the record's own fields. It runs in the submission's transaction.
	Create func(ctx context.Context, request Request, values map[string]any) (int64, error) `json:"-"`
}

// TargetField is one of a record's own fields an answer can fill.
type TargetField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Types are the question types whose answers fit the field.
	Types []Type `json:"types"`
}

// Choice is a record a request can be attached to.
type Choice struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// Record is a target record as forms shows it.
type Record struct {
	Title      string `json:"title"`
	ClientID   int64  `json:"client_id"`
	Href       string `json:"href"`
	PortalHref string `json:"portal_href"`
}

// Targeter is a module that offers records requests can be attached to.
type Targeter interface {
	FormTargets() []Target
}

// targets are the record kinds the installed modules offer.
func targets(ctx context.Context) []Target {
	var found []Target
	for _, module := range core.RegistryFrom(ctx).Modules() {
		if targeter, ok := module.(Targeter); ok {
			found = append(found, targeter.FormTargets()...)
		}
	}

	return found
}

func targetOf(ctx context.Context, kind string) (Target, bool) {
	all := targets(ctx)
	i := slices.IndexFunc(all, func(target Target) bool { return target.Kind == kind })
	if i < 0 {
		return Target{}, false
	}

	return all[i], true
}

// recordOf describes a request's attached record, or nil when it has none or its module is gone.
func recordOf(ctx context.Context, request Request) (*Record, error) {
	if request.RecordType == nil || request.RecordID == nil {
		return nil, nil
	}
	target, ok := targetOf(ctx, *request.RecordType)
	if !ok {
		return nil, nil
	}
	record, err := target.Find(ctx, *request.RecordID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding %s %d: %w", target.Kind, *request.RecordID, err)
	}

	return &record, nil
}
