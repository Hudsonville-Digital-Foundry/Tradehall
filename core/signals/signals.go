// Package signals carries moments a module announces so agents can act on them.
//
// A module lists the signals it sends in its Signals method and sends them with Send. Agents
// subscribe by key, such as support.ticket_opened, without depending on the module that sends it.
package signals

import (
	"context"

	"go.laravel.com/event"
)

type Kind struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Path is the staff page the moment is about, for a phone notification to open, with {key}
	// filled from the signal's Data, such as "/tickets/{ticket_id}".
	Path string `json:"-"`
	// Permission is what a staff member needs to be notified of it. Empty notifies any staff member.
	Permission string `json:"-"`
	// Quiet leaves it out of phone notifications until a person turns it on, for reminders that
	// email already covers, such as a renewal coming up.
	Quiet bool `json:"-"`
}

type Signal struct {
	Key      string
	ClientID *int64
	// Summary is a plain-language account of what happened, handed to an agent as its task.
	Summary string
	// Data holds records the agent can look up with tools, such as {"ticket_id": 4}.
	Data map[string]any
}

func Send(ctx context.Context, key string, clientID *int64, summary string, data map[string]any) error {
	return event.Dispatch(ctx, Signal{Key: key, ClientID: clientID, Summary: summary, Data: data})
}
