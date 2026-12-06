package models

import "time"

// Pin is a sidebar page a user keeps at the top of their sidebar and, on phones, in the tab bar.
type Pin struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Href      string    `json:"href"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
