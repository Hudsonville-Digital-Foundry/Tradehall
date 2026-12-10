package core

import (
	"context"
	"strings"

	"tradehall/actions"
	"tradehall/core/models"
)

// FirstContact is the person to add with a new client, who becomes its primary and billing
// contact. A client's email addresses and phone numbers live on its contacts.
type FirstContact struct {
	Name  *string `json:"name"`
	Title *string `json:"title"`
	Email *string `json:"email"`
	Phone *string `json:"phone"`
}

// Given is true when any of the contact's details were filled in.
func (c FirstContact) Given() bool {
	for _, value := range []*string{c.Name, c.Title, c.Email, c.Phone} {
		if value != nil && strings.TrimSpace(*value) != "" {
			return true
		}
	}

	return false
}

// Problem is what's wrong with the contact, or "" when it can be saved.
func (c FirstContact) Problem() string {
	if c.Given() && (c.Name == nil || strings.TrimSpace(*c.Name) == "") {
		return "Give the contact a name."
	}

	return ""
}

// addFirstContact saves the contact as the client's primary and billing contact, without a
// portal login. It's nil when none was given.
func addFirstContact(ctx context.Context, client models.Client, first FirstContact, by *models.User) (*models.ClientContact, error) {
	if !first.Given() {
		return nil, nil
	}
	contact := models.ClientContact{
		ClientID: client.ID, Name: strings.TrimSpace(*first.Name), Title: blank(first.Title), Email: blank(first.Email),
		Phone: blank(first.Phone), IsPrimary: true, IsBilling: true,
	}

	if err := actions.SaveContact(ctx, &contact, false, by); err != nil {
		return nil, err
	}

	return &contact, nil
}

func blank(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*value)

	return &trimmed
}
