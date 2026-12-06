package models

import (
	"encoding/json/jsontext"
	"time"

	"go.laravel.com/db"
)

// UserPreference is one of a user's own settings, such as their keyboard shortcuts. Read and write
// them through core/preferences.
type UserPreference struct {
	ID        int64                   `json:"id"`
	UserID    int64                   `json:"user_id"`
	Key       string                  `json:"key"`
	Value     db.JSON[jsontext.Value] `json:"value"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}
