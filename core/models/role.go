package models

import "time"

type Role struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// RequiresTwoFactor sends anyone with the role to set up two-factor before anything else.
	RequiresTwoFactor bool      `json:"requires_two_factor" db:",default"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	Permissions []RolePermission `json:"permissions,omitzero" model:"has_many"`
}

type RolePermission struct {
	ID         int64     `json:"id"`
	RoleID     int64     `json:"role_id"`
	Permission string    `json:"permission"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
