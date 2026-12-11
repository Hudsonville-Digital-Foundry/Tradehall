package notifications

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Device is one browser or Home Screen app a person turned notifications on in: the push
// subscription the browser handed over.
type Device struct {
	ID           int64      `json:"id"`
	UserID       int64      `json:"-"`
	Name         string     `json:"name"`
	Endpoint     string     `json:"-"`
	EndpointHash string     `json:"endpoint_hash"`
	P256dh       string     `json:"-"`
	Auth         string     `json:"-"`
	LastSentAt   *time.Time `json:"last_sent_at"`
	LastError    *string    `json:"last_error"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (Device) TableName() string { return "push_devices" }

func createDevicesTable(ctx context.Context) error {
	return schema.Create(ctx, "push_devices", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("endpoint")
		// Endpoints can be longer than an index allows, so they're matched by hash.
		table.String("endpoint_hash").Unique()
		table.String("p256dh")
		table.String("auth")
		table.Timestamp("last_sent_at").Nullable()
		table.String("last_error").Nullable()
		table.Timestamps()
	})
}

func hashEndpoint(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))

	return hex.EncodeToString(sum[:])
}

// Subscription is what the browser's PushManager hands over, plus a name for the device.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Name string `json:"name"`
}

// subscribe saves a person's device, or moves it to them when someone else signed in on it before.
func subscribe(ctx context.Context, userID int64, s Subscription) (Device, error) {
	name := s.Name
	if name == "" {
		name = "This device"
	}
	device, _, err := model.UpdateOrCreate[Device](ctx,
		db.Values{"endpoint_hash": hashEndpoint(s.Endpoint)},
		db.Values{
			"user_id": userID, "name": truncate(name, 120), "endpoint": s.Endpoint,
			"p256dh": s.Keys.P256dh, "auth": s.Keys.Auth, "last_error": nil,
		},
	)

	return device, err
}

func devicesOf(ctx context.Context, userID int64) ([]Device, error) {
	return model.Query[Device]().WhereEq("user_id", userID).OrderBy("id").Get(ctx)
}

func forgetDevice(ctx context.Context, userID, deviceID int64) (bool, error) {
	removed, err := model.Query[Device]().WhereEq("user_id", userID).WhereEq("id", deviceID).Delete(ctx)

	return removed > 0, err
}

func markSent(ctx context.Context, device Device, failure error) error {
	values := db.Values{"last_sent_at": date.Now(ctx), "last_error": nil}
	if failure != nil {
		values = db.Values{"last_error": truncate(failure.Error(), 250)}
	}
	_, err := model.Query[Device]().WhereEq("id", device.ID).Update(ctx, values)

	return err
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	return string(runes[:limit-1]) + "…"
}
