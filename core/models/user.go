package models

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/mail"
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
	// AssignedClientsOnly keeps a staff account, such as an agent's, to the clients it's assigned
	// to on every permission that guards a client's records, whatever its role allows.
	AssignedClientsOnly bool `json:"assigned_clients_only"`

	// TwoFactorSecret is the authenticator key. It is set while two-factor is being set up and
	// only counts once TwoFactorConfirmedAt is set.
	TwoFactorSecret        *crypt.Encrypted[string]   `json:"-"`
	TwoFactorRecoveryCodes *crypt.Encrypted[[]string] `json:"-"`
	TwoFactorConfirmedAt   *time.Time                 `json:"two_factor_confirmed_at"`
	// TwoFactorLastStep is the 30-second period of the last code accepted, so no code works twice.
	TwoFactorLastStep *int64 `json:"-"`
	// TwoFactorMethod is TwoFactorByText for a user who gets codes by text message at
	// TwoFactorPhone, and empty for an authenticator app.
	TwoFactorMethod *string `json:"two_factor_method"`
	TwoFactorPhone  *string `json:"-"`
	// TwoFactorCode is the last code texted or emailed, good until TwoFactorCodeExpiresAt for a few
	// tries.
	TwoFactorCode          *crypt.Encrypted[string] `json:"-"`
	TwoFactorCodeExpiresAt *time.Time               `json:"-"`
	TwoFactorCodeAttempts  int                      `json:"-"`
	// CallPasscode is the hash of the digits staff enter on the phone to take a forwarded support
	// call or start a callback.
	CallPasscode *string `json:"-"`
	// SSOSubject is the single sign-on provider's ID for the person, prefixed with its issuer, set
	// at their first sign-in through it.
	SSOSubject *string `json:"-" db:"sso_subject"`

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

// TwoFactorByText is the two-factor method that texts a code to the user's phone.
const TwoFactorByText = "text"

// HasTwoFactor is true once the user has confirmed an authenticator app or a phone for texted
// codes.
func (u User) HasTwoFactor() bool {
	if u.TwoFactorConfirmedAt == nil {
		return false
	}
	if u.TwoFactorByText() {
		return u.TwoFactorPhone != nil
	}

	return u.TwoFactorSecret != nil
}

// TwoFactorByText says the user gets sign-in codes by text message.
func (u User) TwoFactorByText() bool {
	return u.TwoFactorMethod != nil && *u.TwoFactorMethod == TwoFactorByText
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func (u *User) BelongsToClient(clientID int64) bool {
	return u.ClientID != nil && *u.ClientID == clientID
}

// Can says whether the user holds the permission for at least some records: an allow grant for it,
// whatever its conditions, and no deny grant without conditions. core/access checks a particular
// record.
func (u *User) Can(ctx context.Context, permission string) (bool, error) {
	grants, err := GrantsOf(ctx, u)
	if err != nil {
		return false, err
	}

	allowed := false
	for _, grant := range grants {
		if !grant.Covers(permission) {
			continue
		}
		if grant.Effect == Deny {
			if len(grant.Conditions) == 0 {
				return false, nil
			}
			continue
		}
		allowed = true
	}

	return allowed, nil
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}
