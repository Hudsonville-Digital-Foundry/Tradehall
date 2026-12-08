package integrations

import (
	"context"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// What a log entry records.
const (
	Connected    = "connected"
	Tested       = "tested"
	Disconnected = "disconnected"
)

// Entry is one change to or check of an integration: who did it, when, and how it went.
type Entry struct {
	ID          int64     `json:"id"`
	Integration string    `json:"integration"`
	Action      string    `json:"action"`
	OK          bool      `json:"ok"`
	Message     string    `json:"message"`
	UserID      *int64    `json:"user_id"`
	UserName    *string   `json:"user_name" db:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"-"`
}

func (Entry) TableName() string { return "integration_log" }

// Migrate creates the log table, for core's migrations.
func Migrate(ctx context.Context) error {
	return schema.Create(ctx, "integration_log", func(table *schema.Blueprint) {
		table.ID()
		table.String("integration")
		table.String("action")
		table.Boolean("ok").Default(true)
		table.Text("message")
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Timestamps()

		table.Index("integration", "created_at")
	})
}

// Log records what someone did to an integration. A failed attempt is logged too, with err's
// message. userID is nil for the console.
func Log(ctx context.Context, integration, action string, userID *int64, message string, err error) error {
	entry := Entry{Integration: integration, Action: action, OK: err == nil, Message: message, UserID: userID}
	if err != nil {
		entry.Message = err.Error()
	}

	return model.Create(ctx, &entry)
}

// Recent returns each integration's latest entries, newest first, at most limit each, with the
// name of whoever made them.
func Recent(ctx context.Context, keys []string, limit int) (map[string][]Entry, error) {
	recent := map[string][]Entry{}
	userIDs := []int64{}
	for _, key := range keys {
		entries, err := model.Query[Entry]().WhereEq("integration", key).OrderByDesc("id").Limit(limit).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.UserID != nil {
				userIDs = append(userIDs, *entry.UserID)
			}
		}
		recent[key] = entries
	}
	if len(userIDs) == 0 {
		return recent, nil
	}

	users, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, user := range users {
		names[user.ID] = user.Name
	}
	for _, entries := range recent {
		for i := range entries {
			if entries[i].UserID != nil {
				if name, ok := names[*entries[i].UserID]; ok {
					entries[i].UserName = &name
				}
			}
		}
	}

	return recent, nil
}
