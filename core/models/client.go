package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

type Client struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Email *string `json:"email"`
	Phone *string `json:"phone"`
	Notes *string `json:"notes"`
	// ParentID makes the client a sub-brand of another client, such as one shop of an owner's
	// several. Only one level deep: a parent has no parent of its own.
	ParentID  *int64    `json:"parent_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Users    []User          `json:"users,omitzero" model:"has_many"`
	Contacts []ClientContact `json:"contacts,omitzero" model:"has_many"`
	Parent   *Client         `json:"parent,omitzero" model:"belongs_to,foreign_key=parent_id"`
}

// Recipients are where email for a client goes: its active portal contacts, else its primary
// contact's address, else the client's own address.
func Recipients(ctx context.Context, clientID int64) ([]mail.Recipient, error) {
	users, err := model.Query[User]().WhereEq("client_id", clientID).WhereNull("deactivated_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	recipients := []mail.Recipient{}
	for _, user := range users {
		recipients = append(recipients, user.MailAddress())
	}
	if len(recipients) > 0 {
		return recipients, nil
	}

	primary, err := model.Query[ClientContact]().WhereEq("client_id", clientID).WhereEq("is_primary", true).
		WhereNotNull("email").First(ctx)
	if err == nil {
		return append(recipients, mail.Addr(*primary.Email, primary.Name)), nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	client, err := model.Find[Client](ctx, clientID)
	if err != nil {
		return nil, err
	}
	if client.Email != nil {
		recipients = append(recipients, mail.Addr(*client.Email, client.Name))
	}

	return recipients, nil
}

// BillingRecipients are where invoices, reminders, and receipts go: the client's billing
// contacts, else its parent's when it's a sub-brand billed through the parent's office, else
// the client's usual Recipients.
func BillingRecipients(ctx context.Context, clientID int64) ([]mail.Recipient, error) {
	client, err := model.Find[Client](ctx, clientID)
	if err != nil {
		return nil, err
	}

	for _, id := range []*int64{&client.ID, client.ParentID} {
		if id == nil {
			continue
		}
		contacts, err := model.Query[ClientContact]().WhereEq("client_id", *id).WhereEq("is_billing", true).
			WhereNotNull("email").OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		recipients := []mail.Recipient{}
		for _, contact := range contacts {
			recipients = append(recipients, mail.Addr(*contact.Email, contact.Name))
		}
		if len(recipients) > 0 {
			return recipients, nil
		}
	}

	return Recipients(ctx, clientID)
}
