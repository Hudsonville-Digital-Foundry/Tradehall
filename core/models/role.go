package models

import (
	"time"

	"go.laravel.com/db"
)

type Role struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// RequiresTwoFactor sends anyone with the role to set up two-factor before anything else.
	RequiresTwoFactor bool      `json:"requires_two_factor" db:",default"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`

	Permissions []RolePermission `json:"permissions,omitzero" model:"has_many"`
}

// Effects of a grant. A deny grant wins over every allow grant whose conditions it shares.
const (
	Allow = "allow"
	Deny  = "deny"
)

// Condition narrows a grant to the records, people, or moments it holds for: an attribute, an
// operator, and a value. core/access evaluates them.
type Condition struct {
	Attribute string `json:"attribute"`
	Op        string `json:"op"`
	Value     any    `json:"value,omitempty"`
}

// RolePermission is a grant everyone with the role holds.
type RolePermission struct {
	ID         int64                 `json:"id"`
	RoleID     int64                 `json:"role_id"`
	Permission string                `json:"permission"`
	Effect     string                `json:"effect" db:",default"`
	Conditions *db.JSON[[]Condition] `json:"conditions"`
	CreatedAt  time.Time             `json:"created_at"`
	UpdatedAt  time.Time             `json:"updated_at"`
}

// UserPermission is a grant one person holds on top of their role, so an exception for one person
// needs no role of its own.
type UserPermission struct {
	ID         int64                 `json:"id"`
	UserID     int64                 `json:"user_id"`
	Permission string                `json:"permission"`
	Effect     string                `json:"effect" db:",default"`
	Conditions *db.JSON[[]Condition] `json:"conditions"`
	CreatedAt  time.Time             `json:"created_at"`
	UpdatedAt  time.Time             `json:"updated_at"`
}

// Grant is a role's or a person's grant, whichever it came from.
type Grant struct {
	Permission string      `json:"permission"`
	Effect     string      `json:"effect"`
	Conditions []Condition `json:"conditions,omitempty"`
	// From says where the grant comes from: FromRole, FromPerson, FromPortal, or FromClientLimit.
	From string `json:"from,omitempty"`
}

// Where a grant comes from, for explaining someone's access.
const (
	FromRole        = "role"
	FromPerson      = "person"
	FromPortal      = "portal"
	FromClientLimit = "assigned_clients_only"
)

// Covers says whether the grant is for permission, or for every permission.
func (g Grant) Covers(permission string) bool {
	return g.Permission == permission || g.Permission == EveryPermission
}
