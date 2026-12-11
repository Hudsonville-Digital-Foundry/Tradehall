// Package live keeps open pages current without a reload.
//
// A module announces a change by dispatching an event that implements broadcast.Event, such as
// support.TicketChanged, and a page makes a prop follow it with inertia's Live or LiveOn, as the
// framework's broadcasting guide describes. Tradehall carries those broadcasts itself rather than
// through a Reverb server, so a self-hosted install needs nothing more: Store writes each one to
// the live_events table, from whichever process dispatched it (the web server, the queue worker
// or the scheduler), and Stream sends them to open pages as server-sent events. The browser half
// is resources/js/lib/live.ts, the Inertia live transport that reads that stream.
package live

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

const table = "live_events"

// keep is how long a broadcast stays in the table: long enough for a page whose stream dropped to
// catch up when it reconnects. A page away longer reloads everything it follows instead.
const keep = time.Hour

// Migrate creates the table, for core's migrations.
func Migrate(ctx context.Context) error {
	return schema.Create(ctx, table, func(table *schema.Blueprint) {
		table.ID()
		table.String("channel")
		table.String("event")
		table.Timestamp("created_at")

		table.Index("channel", "id")
		table.Index("created_at")
	})
}

// Store records a dispatched broadcast event for open pages. Core registers it as a listener on
// every event that implements broadcast.Event, so it runs after the change commits. A failure is
// logged rather than returned: a page that misses one update is no reason to fail the change.
func Store(ctx context.Context, e broadcast.Event) error {
	if when, ok := e.(interface{ BroadcastWhen() bool }); ok && !when.BroadcastWhen() {
		return nil
	}
	channels := e.BroadcastOn()
	if len(channels) == 0 {
		return nil
	}

	name := broadcast.EventName(e)
	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(channels))
	for _, channel := range channels {
		rows = append(rows, db.Values{"channel": channel.String(), "event": name, "created_at": now})
	}

	if err := db.Table(table).Insert(ctx, rows...); err != nil {
		slog.WarnContext(ctx, "live: couldn't record a broadcast for open pages", "event", name, "error", err)
	}

	return nil
}

// Prune deletes broadcasts too old for any page to still want.
func Prune(ctx context.Context) (int64, error) {
	return db.Table(table).Where("created_at", "<", date.Now(ctx).Add(-keep)).Delete(ctx)
}

// Channel is a private channel open pages may follow, such as "support.tickets.{ticket}", with
// who may. Each {name} matches one dot-separated part and reaches Allow in params.
type Channel struct {
	Pattern string
	Allow   func(ctx context.Context, user *models.User, params map[string]string) (bool, error)
}

// Staff is a channel any staff member may follow, for pages that show only whether something
// changed and reload the rest through their own permission checks.
func Staff(pattern string) Channel {
	return Channel{Pattern: pattern, Allow: func(_ context.Context, user *models.User, _ map[string]string) (bool, error) {
		return user.IsStaff(), nil
	}}
}

// Match reports whether name fits the pattern, with the values of its {params}.
func (c Channel) Match(name string) (map[string]string, bool) {
	want := strings.Split(c.Pattern, ".")
	got := strings.Split(name, ".")
	if len(want) != len(got) {
		return nil, false
	}

	params := map[string]string{}
	for i, part := range want {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			if got[i] == "" {
				return nil, false
			}
			params[part[1:len(part)-1]] = got[i]
			continue
		}
		if part != got[i] {
			return nil, false
		}
	}

	return params, true
}

// Authorize keeps the channels user may follow. Only private channels are offered, so a channel
// no module defined is never followed.
func Authorize(ctx context.Context, user *models.User, defined []Channel, asked []broadcast.Channel) ([]string, error) {
	allowed := []string{}
	for _, channel := range asked {
		if channel.Kind() != broadcast.PrivateChannel {
			continue
		}
		for _, definition := range defined {
			params, ok := definition.Match(channel.Name())
			if !ok {
				continue
			}
			ok, err := definition.Allow(ctx, user, params)
			if err != nil {
				return nil, fmt.Errorf("live: authorizing %s: %w", channel, err)
			}
			if ok {
				allowed = append(allowed, channel.String())
			}
			break
		}
	}

	return allowed, nil
}

// Broadcast is one stored broadcast, as a page receives it.
type Broadcast struct {
	ID      int64  `json:"-" db:"id"`
	Channel string `json:"channel" db:"channel"`
	Event   string `json:"event" db:"event"`
}

// Start is where a page that just loaded starts following: a few seconds back, so a change made
// between rendering the page and opening its stream still reaches it. A change the page already
// shows costs one extra reload.
func Start(ctx context.Context) (int64, error) {
	ids, err := db.Table(table).Where("created_at", "<", date.Now(ctx).Add(-5*time.Second)).OrderByDesc("id").Limit(1).Pluck[int64](ctx, "id")
	if err != nil || len(ids) == 0 {
		return 0, err
	}

	return ids[0], nil
}

// Since returns the broadcasts on channels after the one with ID after, oldest first.
func Since(ctx context.Context, channels []string, after int64) ([]Broadcast, error) {
	if len(channels) == 0 {
		return nil, nil
	}

	return db.Table(table).Select("id", "channel", "event").
		WhereIn("channel", channels).
		Where("id", ">", after).
		OrderBy("id").
		Limit(200).
		Get[Broadcast](ctx)
}

// PruneCommand deletes old broadcasts. Core schedules it hourly.
type PruneCommand struct{}

func (*PruneCommand) Name() string { return "live:prune" }
func (*PruneCommand) Description() string {
	return "Delete live update broadcasts open pages no longer need"
}

func (*PruneCommand) Run(ctx context.Context, out *console.Console) error {
	deleted, err := Prune(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Deleted %d live update broadcasts.", deleted))

	return nil
}

// Prop is a page prop that reloads when any of events arrives on channel, for a handler that has
// already loaded the value. Inertia reloads every prop following the same event in one request.
func Prop[T any](value T, channel broadcast.Channel, events ...broadcast.Event) *inertia.Prop {
	return inertia.Lazy(func(context.Context) (T, error) { return value, nil }).LiveOn(channel, events...)
}

// Follow is an event on a channel that a prop reloads for.
type Follow struct {
	Channel broadcast.Channel
	Event   broadcast.Event
}
