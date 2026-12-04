package models

import (
	"encoding/json/jsontext"
	"time"

	"go.laravel.com/db"
)

// Setting is one stored setting. Read and write them through core/settings.
type Setting struct {
	ID        int64                   `json:"id"`
	Key       string                  `json:"key"`
	Value     db.JSON[jsontext.Value] `json:"value"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}
