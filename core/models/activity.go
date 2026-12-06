package models

import "time"

// Activity is one line on a client's timeline, written by whichever module did the work.
type Activity struct {
	ID              int64     `json:"id"`
	ClientID        int64     `json:"client_id"`
	UserID          *int64    `json:"user_id"`
	Module          string    `json:"module"`
	Description     string    `json:"description"`
	URL             *string   `json:"url"`
	VisibleToClient bool      `json:"visible_to_client" db:",default"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
