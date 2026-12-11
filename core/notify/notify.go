// Package notify sends staff notifications to their phones and browsers, for moments that aren't
// signals, such as an agent waiting for approval. Every signal notifies too, through its Kind's
// Path and Permission, so a module that already sends a signal needs nothing here.
//
// A module lists the notifications it sends in its Notifications method and sends them with Send.
// The notifications module delivers them to the people who turned that kind on.
package notify

import (
	"context"

	"go.laravel.com/event"
)

// Kind is one sort of notification a person can turn on or off under Settings > Notifications.
type Kind struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Permission is what a staff member needs to get it. Empty lets any staff member.
	Permission string `json:"-"`
	// Quiet leaves it off until a person turns it on.
	Quiet bool `json:"-"`
}

// Note is one notification.
type Note struct {
	Kind  string
	Title string
	Body  string
	// Path is the staff page it opens, such as /agent-runs/4.
	Path string
	// ClientID narrows it to staff who may see that client.
	ClientID *int64
	// UserIDs narrows it to these people. Empty sends it to everyone who turned the kind on.
	UserIDs []int64
}

func Send(ctx context.Context, note Note) error {
	return event.Dispatch(ctx, note)
}
