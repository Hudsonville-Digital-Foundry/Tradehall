package models

import (
	"context"
	"time"

	"go.laravel.com/model"
)

type Client struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     *string   `json:"email"`
	Phone     *string   `json:"phone"`
	Notes     *string   `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Users []User `json:"users,omitzero" model:"has_many"`
}

// Recipient is someone email about a client goes to.
type Recipient struct {
	Email string
	Name  string
}

// Recipients are where email for a client goes: its portal contacts, or the client's own address
// when it has none.
func Recipients(ctx context.Context, clientID int64) ([]Recipient, error) {
	contacts, err := model.Query[User]().WhereEq("client_id", clientID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	recipients := []Recipient{}
	for _, contact := range contacts {
		recipients = append(recipients, Recipient{Email: contact.Email, Name: contact.Name})
	}
	if len(recipients) > 0 {
		return recipients, nil
	}

	client, err := model.Find[Client](ctx, clientID)
	if err != nil {
		return nil, err
	}
	if client.Email != nil {
		recipients = append(recipients, Recipient{Email: *client.Email, Name: client.Name})
	}

	return recipients, nil
}
