package models

import (
	"context"
	"time"

	"go.laravel.com/model"
)

// ClientContact is a person at a client. A contact needs no login: UserID links the portal
// account of one who has been invited, and that account keeps its name and email in step.
type ClientContact struct {
	ID        int64   `json:"id"`
	ClientID  int64   `json:"client_id"`
	UserID    *int64  `json:"user_id"`
	Name      string  `json:"name"`
	Title     *string `json:"title"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	Notes     *string `json:"notes"`
	IsPrimary bool    `json:"is_primary"`
	IsBilling bool    `json:"is_billing"`
	// ReplyChannel is how the contact likes to hear about tickets they open in the portal or
	// that staff open for them. A ticket they text or email in stays on that channel instead.
	ReplyChannel ReplyChannel `json:"reply_channel" db:",default"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

// ReplyChannel is how a client hears back about a ticket.
type ReplyChannel string

const (
	ReplyByEmail ReplyChannel = "email"
	ReplyByText  ReplyChannel = "text"
)

// ReplyChannels are the channels a contact or ticket can use.
var ReplyChannels = []ReplyChannel{ReplyByEmail, ReplyByText}

// Valid is true for a channel Tradehall can reply on.
func (c ReplyChannel) Valid() bool {
	return c == ReplyByEmail || c == ReplyByText
}

// Mobile is the contact's phone as a number texts can go to.
func (c ClientContact) Mobile() (string, bool) {
	if c.Phone == nil {
		return "", false
	}

	return PhoneNumber(*c.Phone)
}

// HasMobile is true when the contact's phone reads as a number texts can go to.
func (c ClientContact) HasMobile() bool {
	_, ok := c.Mobile()
	return ok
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

// PrimaryContacts are the primary contacts of the given clients, by client ID.
func PrimaryContacts(ctx context.Context, clientIDs ...int64) (map[int64]ClientContact, error) {
	found := map[int64]ClientContact{}
	if len(clientIDs) == 0 {
		return found, nil
	}
	ids := make([]any, len(clientIDs))
	for i, id := range clientIDs {
		ids[i] = id
	}
	contacts, err := model.Query[ClientContact]().WhereIn("client_id", ids).WhereEq("is_primary", true).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, contact := range contacts {
		found[contact.ClientID] = contact
	}

	return found, nil
}

// OrHasContactMatching widens a client search to clients with a contact whose name, email, or
// phone matches pattern.
func OrHasContactMatching(q *model.Builder[Client], pattern string) *model.Builder[Client] {
	return q.OrWhereRaw("exists (select 1 from client_contacts match_contacts where match_contacts.client_id = clients.id and "+
		"(lower(match_contacts.name) like lower(?) or lower(match_contacts.email) like lower(?) or match_contacts.phone like ?))",
		pattern, pattern, pattern)
}

// ContactToAddress is who a printed invoice or contract is addressed to: the client's first
// billing contact when billing is true, else its primary contact. It's nil when there is none.
func ContactToAddress(ctx context.Context, clientID int64, billing bool) (*ClientContact, error) {
	contacts, err := model.Query[ClientContact]().WhereEq("client_id", clientID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	if billing {
		for _, contact := range contacts {
			if contact.IsBilling {
				return &contact, nil
			}
		}
	}
	for _, contact := range contacts {
		if contact.IsPrimary {
			return &contact, nil
		}
	}

	return nil, nil
}
