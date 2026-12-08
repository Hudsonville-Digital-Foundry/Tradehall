package core

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// reencryptCommand moves every value still encrypted with a key in APP_PREVIOUS_KEYS to APP_KEY:
// secrets in core/settings, such as the keys Settings > Integrations saved, and each module's
// EncryptedColumns. Run it after rotating APP_KEY, then drop the old key.
type reencryptCommand struct{}

func (*reencryptCommand) Name() string { return "secrets:reencrypt" }

func (*reencryptCommand) Description() string {
	return "Encrypt every saved secret with APP_KEY, after rotating it (see docs/integrations.md)"
}

type rekeyed struct {
	ID    int64   `db:"id"`
	Value *string `db:"value"`
}

func (*reencryptCommand) Run(ctx context.Context, out *console.Console) error {
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return err
	}
	if len(encrypter.Keys()) < 2 {
		out.Info("APP_PREVIOUS_KEYS is empty, so nothing can be encrypted with an old key.")
		return nil
	}

	settingsMoved, err := reencryptSettings(ctx, encrypter)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Settings: re-encrypted %d.", settingsMoved))

	for _, column := range RegistryFrom(ctx).EncryptedColumns() {
		moved, err := reencryptColumn(ctx, encrypter, column)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", column.Table, column.Column, err)
		}
		out.Info(fmt.Sprintf("%s.%s: re-encrypted %d.", column.Table, column.Column, moved))
	}
	out.Success("Every secret Tradehall knows of is encrypted with APP_KEY. You can remove the old key from APP_PREVIOUS_KEYS.")

	return nil
}

// rekey returns payload encrypted with the current key, and whether it needed it: false for a
// value already on the current key and for one that isn't encrypted at all.
func rekey(encrypter *crypt.Encrypter, payload string) (string, bool) {
	var value crypt.Encrypted[string]
	if err := value.Decrypt(encrypter, payload); err != nil || !value.UsesPreviousKey() {
		return payload, false
	}

	return encrypter.EncryptString(value.Value), true
}

func reencryptSettings(ctx context.Context, encrypter *crypt.Encrypter) (int, error) {
	rows, err := model.Query[models.Setting]().Get(ctx)
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, row := range rows {
		var value any
		if err := json.Unmarshal(row.Value.V, &value); err != nil {
			continue
		}
		count := 0
		value = rekeyAll(encrypter, value, &count)
		if count == 0 {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return moved, err
		}
		if err := model.Update(ctx, &row, db.Values{"value": db.NewJSON(jsontext.Value(encoded))}); err != nil {
			return moved, err
		}
		moved += count
	}

	return moved, nil
}

// rekeyAll walks a setting's JSON and re-encrypts every string that was encrypted with an old key.
func rekeyAll(encrypter *crypt.Encrypter, value any, count *int) any {
	switch v := value.(type) {
	case string:
		if next, ok := rekey(encrypter, v); ok {
			*count++
			return next
		}
	case map[string]any:
		for key, item := range v {
			v[key] = rekeyAll(encrypter, item, count)
		}
	case []any:
		for i, item := range v {
			v[i] = rekeyAll(encrypter, item, count)
		}
	}

	return value
}

func reencryptColumn(ctx context.Context, encrypter *crypt.Encrypter, column EncryptedColumn) (int, error) {
	exists, err := schema.HasColumn(ctx, column.Table, column.Column)
	if err != nil || !exists {
		return 0, err
	}
	moved := 0
	query := db.Table(column.Table).Select("id", column.Column+" as value").WhereNotNull(column.Column)
	for rows, err := range query.ChunkByID[rekeyed](ctx, 200, "id") {
		if err != nil {
			return moved, err
		}
		for _, row := range rows {
			next, ok := rekey(encrypter, *row.Value)
			if !ok {
				continue
			}
			if _, err := db.Table(column.Table).WhereEq("id", row.ID).Update(ctx, db.Values{column.Column: next}); err != nil {
				return moved, err
			}
			moved++
		}
	}

	return moved, nil
}
