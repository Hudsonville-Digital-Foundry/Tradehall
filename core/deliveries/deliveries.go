// Package deliveries keeps, for each email address and phone number Tradehall sends to, whether
// it still takes messages and what became of the last one, from the providers' webhooks: SendGrid's
// event webhook for email and Twilio's status callbacks and STOP replies for texts. Contact cards
// show it, so staff see a bounced address or an opted-out phone before they wonder why a client
// never answered.
package deliveries

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Channel is how a message went.
type Channel string

const (
	Email Channel = "email"
	Text  Channel = "text"
)

// What became of the last message to an address.
const (
	Sent        = "sent"
	Delivered   = "delivered"
	Deferred    = "deferred"
	Bounced     = "bounced"
	Blocked     = "blocked"
	Dropped     = "dropped"
	Failed      = "failed"
	Undelivered = "undelivered"
)

// Status is one address's standing.
type Status struct {
	ID      int64   `json:"-"`
	Channel Channel `json:"channel"`
	Address string  `json:"address"`
	// Subscribed is false once the address unsubscribed, reported spam, hard-bounced, or replied
	// STOP. Reason says which.
	Subscribed bool       `json:"subscribed"`
	Reason     *string    `json:"reason"`
	ChangedAt  *time.Time `json:"changed_at"`
	// LastStatus is what the provider last said about a message to the address, with its detail.
	LastStatus   *string    `json:"last_status"`
	LastDetail   *string    `json:"last_detail"`
	LastStatusAt *time.Time `json:"last_status_at"`
	CreatedAt    time.Time  `json:"-"`
	UpdatedAt    time.Time  `json:"-"`
}

func (Status) TableName() string { return "delivery_statuses" }

// Migrate creates the table, for core's migrations.
func Migrate(ctx context.Context) error {
	return schema.Create(ctx, "delivery_statuses", func(table *schema.Blueprint) {
		table.ID()
		table.String("channel")
		table.String("address")
		table.Boolean("subscribed").Default(true)
		table.Text("reason").Nullable()
		table.Timestamp("changed_at").Nullable()
		table.String("last_status").Nullable()
		table.Text("last_detail").Nullable()
		table.Timestamp("last_status_at").Nullable()
		table.Timestamps()

		table.Unique("channel", "address")
	})
}

// Normalize is the form addresses are kept in: email lowercased; phones as given, in E.164.
func Normalize(channel Channel, address string) string {
	address = strings.TrimSpace(address)
	if channel == Email {
		return strings.ToLower(address)
	}

	return address
}

// Record notes what became of the last message to address. An event older than the one already
// kept is ignored, since providers don't promise to report in order.
func Record(ctx context.Context, channel Channel, address, status, detail string, at time.Time) error {
	row, err := find(ctx, channel, address)
	if err != nil || (row.LastStatusAt != nil && at.Before(*row.LastStatusAt)) {
		return err
	}

	return save(ctx, row, db.Values{"last_status": status, "last_detail": nullable(detail), "last_status_at": at})
}

// Unsubscribe notes that address takes no more messages, and why.
func Unsubscribe(ctx context.Context, channel Channel, address, reason string) error {
	row, err := find(ctx, channel, address)
	if err != nil {
		return err
	}

	return save(ctx, row, db.Values{"subscribed": false, "reason": reason, "changed_at": date.Now(ctx)})
}

// Resubscribe notes that address takes messages again.
func Resubscribe(ctx context.Context, channel Channel, address string) error {
	row, err := find(ctx, channel, address)
	if err != nil || row.Subscribed {
		return err
	}

	return save(ctx, row, db.Values{"subscribed": true, "reason": nil, "changed_at": date.Now(ctx)})
}

// For looks up the kept standing of each address, keyed by the address as given. Addresses
// nothing is known about are left out.
func For(ctx context.Context, channel Channel, addresses ...string) (map[string]Status, error) {
	byNormal := map[string]string{}
	for _, address := range addresses {
		if address != "" {
			byNormal[Normalize(channel, address)] = address
		}
	}
	found := map[string]Status{}
	if len(byNormal) == 0 {
		return found, nil
	}
	normal := make([]string, 0, len(byNormal))
	for n := range byNormal {
		normal = append(normal, n)
	}

	rows, err := model.Query[Status]().WhereEq("channel", channel).WhereIn("address", normal).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		found[byNormal[row.Address]] = row
	}

	return found, nil
}

func find(ctx context.Context, channel Channel, address string) (Status, error) {
	row, _, err := model.FirstOrCreate[Status](ctx,
		db.Values{"channel": channel, "address": Normalize(channel, address)},
		db.Values{"subscribed": true})

	return row, err
}

func save(ctx context.Context, row Status, values db.Values) error {
	values["updated_at"] = date.Now(ctx)
	_, err := db.Table("delivery_statuses").WhereEq("id", row.ID).Update(ctx, values)

	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}

	return s
}
