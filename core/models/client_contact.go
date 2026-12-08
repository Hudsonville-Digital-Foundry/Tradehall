package models

import (
	"context"
	"time"

	"go.laravel.com/model"
)

// ClientContact is a person at a client. A contact needs no login: UserID links the portal
// account of one who has been invited, and that account keeps its name and email in step.
type ClientContact struct {
	ID        int64     `json:"id"`
	ClientID  int64     `json:"client_id"`
	UserID    *int64    `json:"user_id"`
	Name      string    `json:"name"`
	Title     *string   `json:"title"`
	Email     *string   `json:"email"`
	Phone     *string   `json:"phone"`
	Notes     *string   `json:"notes"`
	IsPrimary bool      `json:"is_primary"`
	IsBilling bool      `json:"is_billing"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

// HasPortal is true while the contact's portal account can sign in.
func (c ClientContact) HasPortal() bool {
	return c.User != nil && c.User.IsActive()
}

// ContactsOf lists a client's contacts, the primary first, with their portal accounts.
func ContactsOf(ctx context.Context, clientID int64) ([]ClientContact, error) {
	return model.Query[ClientContact]().With("user").WhereEq("client_id", clientID).
		OrderByDesc("is_primary").OrderBy("name").Get(ctx)
}
