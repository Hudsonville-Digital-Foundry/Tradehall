// Package preferences stores each user's own settings, such as their keyboard shortcuts, as JSON
// under a key. Settings for the whole business belong in core/settings instead.
package preferences

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// Get returns the user's stored value, with false when they never set it or it no longer matches T.
func Get[T any](ctx context.Context, userID int64, key string) (T, bool, error) {
	var value T

	preference, err := model.Query[models.UserPreference]().WhereEq("user_id", userID).WhereEq("key", key).First(ctx)
	if db.IsNotFound(err) {
		return value, false, nil
	}
	if err != nil {
		return value, false, err
	}

	if err := json.Unmarshal(preference.Value.V, &value); err != nil {
		slog.WarnContext(ctx, "ignoring a stored preference that no longer parses", "key", key, "error", err)

		return value, false, nil
	}

	return value, true, nil
}

func Put(ctx context.Context, userID int64, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}

	_, _, err = model.UpdateOrCreate[models.UserPreference](ctx,
		db.Values{"user_id": userID, "key": key},
		db.Values{"value": db.NewJSON(jsontext.Value(encoded))},
	)

	return err
}

func Forget(ctx context.Context, userID int64, key string) error {
	_, err := model.Query[models.UserPreference]().WhereEq("user_id", userID).WhereEq("key", key).Delete(ctx)

	return err
}
