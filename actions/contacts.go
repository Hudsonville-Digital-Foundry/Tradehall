package actions

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"tradehall/core/models"
)

// ContactProblem is a reason a contact can't be saved, for the form field it names.
type ContactProblem struct {
	Field   string
	Message string
}

func (p *ContactProblem) Error() string {
	return p.Message
}

// SaveContact creates or updates a client's contact. Portal turns the contact's login on or
// off: turning it on creates an account, or reactivates the one they had, and emails an
// invitation to choose a password. Turning it off deactivates the account and keeps it, so
// tickets and messages they wrote keep their author.
func SaveContact(ctx context.Context, contact *models.ClientContact, portal bool, by *models.User) error {
	contact.Name = strings.TrimSpace(contact.Name)
	if contact.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*contact.Email))
		contact.Email = &email
		if email == "" {
			contact.Email = nil
		}
	}
	if portal && contact.Email == nil {
		return &ContactProblem{"email", "A portal login needs an email address."}
	}
	if contact.ReplyChannel == "" {
		contact.ReplyChannel = models.ReplyByEmail
	}
	if !contact.ReplyChannel.Valid() {
		return &ContactProblem{"reply_channel", "Choose email or text."}
	}
	if contact.ReplyChannel == models.ReplyByText && !contact.HasMobile() {
		return &ContactProblem{"reply_channel", "Add a phone number that takes texts to hear back by text."}
	}

	var account *models.User
	if contact.UserID != nil {
		found, err := model.Find[models.User](ctx, *contact.UserID)
		if err != nil {
			return err
		}
		account = &found
	}
	if contact.Email != nil {
		other := model.Query[models.User]().WhereEq("email", *contact.Email)
		if account != nil {
			other = other.WhereNe("id", account.ID)
		}
		existing, err := other.First(ctx)
		switch {
		case db.IsNotFound(err):
		case err != nil:
			return err
		case account == nil && portal && existing.BelongsToClient(contact.ClientID):
			linked, err := model.Query[models.ClientContact]().WhereEq("user_id", existing.ID).Exists(ctx)
			if err != nil {
				return err
			}
			if linked {
				return &ContactProblem{"email", "Another contact already uses that email for their portal login."}
			}
			account = &existing
		case account != nil || portal:
			return &ContactProblem{"email", "Another account already uses that email."}
		}
	}

	invite := false
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if contact.IsPrimary {
			others := db.Table("client_contacts").WhereEq("client_id", contact.ClientID).WhereEq("is_primary", true)
			if contact.ID != 0 {
				others = others.WhereNe("id", contact.ID)
			}
			if _, err := others.Update(ctx, db.Values{"is_primary": false}); err != nil {
				return err
			}
		}

		if portal && account == nil {
			password, err := hash.Make(ctx, str.Random(48))
			if err != nil {
				return err
			}
			account = &models.User{Name: contact.Name, Email: *contact.Email, ClientID: &contact.ClientID, Password: password}
			if err := model.Create(ctx, account); err != nil {
				return err
			}
			invite = true
		} else if account != nil {
			values := db.Values{"name": contact.Name}
			if contact.Email != nil {
				values["email"] = *contact.Email
			}
			switch {
			case portal && !account.IsActive():
				values["deactivated_at"] = nil
				invite = true
			case !portal && account.IsActive():
				password, err := hash.Make(ctx, str.Random(48))
				if err != nil {
					return err
				}
				values["deactivated_at"] = date.Now(ctx)
				values["password"] = password
			}
			if err := model.Update(ctx, account, values); err != nil {
				return err
			}
		}
		if account != nil {
			contact.UserID = &account.ID
		}

		if contact.ID == 0 {
			return model.Create(ctx, contact)
		}

		// The contact already holds the new values, so a model update would find nothing changed.
		_, err := db.Table("client_contacts").WhereEq("id", contact.ID).Update(ctx, db.Values{
			"updated_at": date.Now(ctx),
			"user_id":    contact.UserID, "name": contact.Name, "title": contact.Title, "email": contact.Email,
			"phone": contact.Phone, "notes": contact.Notes, "is_primary": contact.IsPrimary, "is_billing": contact.IsBilling,
			"reply_channel": contact.ReplyChannel,
		})

		return err
	})
	if err != nil {
		return err
	}
	contact.User = account

	if invite {
		return SendInvitation(ctx, account, by)
	}

	return nil
}

// RemoveContact deletes a contact and turns off their portal login.
func RemoveContact(ctx context.Context, contact *models.ClientContact) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if contact.UserID != nil {
			password, err := hash.Make(ctx, str.Random(48))
			if err != nil {
				return err
			}
			_, err = db.Table("users").WhereEq("id", *contact.UserID).WhereNull("deactivated_at").
				Update(ctx, db.Values{"deactivated_at": date.Now(ctx), "password": password})
			if err != nil {
				return err
			}
		}

		return model.Delete(ctx, contact)
	})
}

// SyncContact keeps the contact of a portal account that Settings > Users created or changed
// in step with it, adding one when the account has none.
func SyncContact(ctx context.Context, account *models.User) error {
	if account.ClientID == nil {
		return nil
	}

	contact, err := model.Query[models.ClientContact]().WhereEq("user_id", account.ID).First(ctx)
	if db.IsNotFound(err) {
		email := account.Email

		return model.Create(ctx, &models.ClientContact{
			ClientID: *account.ClientID, UserID: &account.ID, Name: account.Name, Email: &email,
		})
	}
	if err != nil {
		return err
	}

	values := db.Values{"name": account.Name, "email": account.Email}
	if contact.ClientID != *account.ClientID {
		values["client_id"] = *account.ClientID
		values["is_primary"] = false
		values["is_billing"] = false
	}

	return model.Update(ctx, &contact, values)
}
