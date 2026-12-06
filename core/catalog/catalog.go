// Package catalog is the list of events Tradehall announces with stable keys and example
// payloads, for anything outside the module that fired them: automations today, and outgoing
// webhooks and the API later.
//
// A module lists the events it publishes in its Events method and publishes them with Publish,
// usually from a listener of its own typed event. Unlike signals, which are only for moments a
// client caused, catalog events cover every change, including those staff, agents, and
// automations make.
package catalog

import (
	"context"

	"go.laravel.com/event"
)

// Kind describes one event in the catalog.
type Kind struct {
	// Key is <module>.<thing>_<past tense verb>, such as invoicing.invoice_paid. It never changes
	// once released, so scripts written against it keep working.
	Key         string `json:"key"`
	Module      string `json:"module"`
	Label       string `json:"label"`
	Description string `json:"description"`
	// Example is a payload as Publish would send it, for the script editor, sample dry runs, and
	// the agent that drafts automations.
	Example map[string]any `json:"example"`
}

// Event is one published event.
type Event struct {
	Key      string
	ClientID *int64
	// Data is the payload: JSON-ready records named by kind, such as {"invoice": {...}}.
	Data map[string]any
	// ActorID is the automation account whose run caused the event, if any, so an automation
	// never fires on its own actions.
	ActorID *int64
	// Depth counts how many automation runs led to this event, to stop chains between automations.
	Depth int
}

// Publish announces an event. A context from an automation run carries its account and depth,
// which the event inherits.
func Publish(ctx context.Context, key string, clientID *int64, data map[string]any) error {
	e := Event{Key: key, ClientID: clientID, Data: data}
	if origin, ok := ctx.Value(originKey{}).(Origin); ok {
		e.ActorID = &origin.ActorID
		e.Depth = origin.Depth
	}

	return event.Dispatch(ctx, e)
}

// Origin is the automation run a context belongs to.
type Origin struct {
	ActorID int64
	Depth   int
}

type originKey struct{}

// WithOrigin marks events published with the returned context as caused by an automation run.
func WithOrigin(ctx context.Context, origin Origin) context.Context {
	return context.WithValue(ctx, originKey{}, origin)
}
