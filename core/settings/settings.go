// Package settings stores settings an installation changes at runtime, such as its branding.
//
// Each setting is a JSON value under a key. Name keys <module>.<thing>, such as
// branding.profile or support.auto_close, so modules don't collide. Settings that come from the
// environment, such as API keys, belong in a package's config instead.
package settings

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// Get returns the stored value, with false when the key was never set or no longer matches T.
func Get[T any](ctx context.Context, key string) (T, bool, error) {
	var value T

	setting, err := model.Query[models.Setting]().WhereEq("key", key).First(ctx)
	if db.IsNotFound(err) {
		return value, false, nil
	}
	if err != nil {
		return value, false, err
	}

	if err := json.Unmarshal(setting.Value.V, &value); err != nil {
		slog.WarnContext(ctx, "ignoring a stored setting that no longer parses", "key", key, "error", err)

		return value, false, nil
	}

	return value, true, nil
}

func Put(ctx context.Context, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}

	_, _, err = model.UpdateOrCreate[models.Setting](ctx,
		db.Values{"key": key},
		db.Values{"value": db.NewJSON(jsontext.Value(encoded))},
	)

	return err
}

func Forget(ctx context.Context, key string) error {
	_, err := model.Query[models.Setting]().WhereEq("key", key).Delete(ctx)

	return err
}
