package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

// EveryPermission is the grant that passes every permission check. The owner's role holds it.
const EveryPermission = "*"

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	ClientID        *int64     `json:"client_id"`
	RoleID          *int64     `json:"role_id"`
	DeactivatedAt   *time.Time `json:"deactivated_at"`

	// TwoFactorSecret is the authenticator key. It is set while two-factor is being set up and
	// only counts once TwoFactorConfirmedAt is set.
	TwoFactorSecret        *crypt.Encrypted[string]   `json:"-"`
	TwoFactorRecoveryCodes *crypt.Encrypted[[]string] `json:"-"`
	TwoFactorConfirmedAt   *time.Time                 `json:"two_factor_confirmed_at"`
	// TwoFactorLastStep is the 30-second period of the last code accepted, so no code works twice.
	TwoFactorLastStep *int64 `json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Client *Client `json:"client,omitzero" model:"belongs_to"`
	Role   *Role   `json:"role,omitzero" model:"belongs_to"`
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

// IsStaff tells staff, who work for the service business, from a client's contacts.
func (u *User) IsStaff() bool {
	return u.ClientID == nil
}

// IsActive is false for deactivated users, who can't log in and hold no permissions.
func (u *User) IsActive() bool {
	return u.DeactivatedAt == nil
}

// IsServiceAccount is true for accounts under the reserved .invalid domain, such as an AI
// agent's, which never receive email or log in with a password.
func (u *User) IsServiceAccount() bool {
	return strings.HasSuffix(u.Email, ".invalid")
}

// HasTwoFactor is true once the user has confirmed an authenticator app.
func (u User) HasTwoFactor() bool {
	return u.TwoFactorConfirmedAt != nil && u.TwoFactorSecret != nil
}

func (u *User) BelongsToClient(clientID int64) bool {
	return u.ClientID != nil && *u.ClientID == clientID
}

// Can reports whether the user's role grants the permission, or every permission.
func (u *User) Can(ctx context.Context, permission string) (bool, error) {
	if u.RoleID == nil || !u.IsActive() {
		return false, nil
	}

	return model.Query[RolePermission]().
		WhereEq("role_id", *u.RoleID).
		WhereIn("permission", []string{permission, EveryPermission}).
		Exists(ctx)
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}
