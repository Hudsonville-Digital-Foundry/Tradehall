package sso

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// Match is the staff account a provider sign-in reaches.
type Match struct {
	User *models.User
	// Linked is true when this sign-in linked the account to the provider, matching it by email.
	Linked bool
	// Refused says why nobody was signed in, in words for the login page. User may still be set,
	// for the audit log.
	Refused string
}

// Account finds the staff account for a provider identity: the one already linked to it, or else
// the one with its email, which it then links. It never creates an account, so a sign-in only
// works for someone an owner already added or invited.
func Account(ctx context.Context, cfg Config, identity Identity) (Match, error) {
	linked, err := model.Query[models.User]().WhereEq("sso_subject", identity.Subject).First(ctx)
	switch {
	case err == nil:
		return check(&linked), nil
	case !db.IsNotFound(err):
		return Match{}, err
	}

	user, err := model.Query[models.User]().WhereEq("email", identity.Email).WhereNull("client_id").First(ctx)
	if db.IsNotFound(err) {
		return Match{Refused: "No staff account here uses " + identity.Email + ". Ask an owner to add you first."}, nil
	}
	if err != nil {
		return Match{}, err
	}
	if user.SSOSubject != nil {
		return Match{User: &user, Refused: "This staff account is linked to a different " + cfg.ButtonLabel() + " account. Ask an owner to unlink it."}, nil
	}
	if match := check(&user); match.Refused != "" {
		return match, nil
	}

	values := db.Values{"sso_subject": identity.Subject}
	if user.EmailVerifiedAt == nil {
		values["email_verified_at"] = date.Now(ctx)
	}
	if err := model.Update(ctx, &user, values); err != nil {
		return Match{}, err
	}

	return Match{User: &user, Linked: true}, nil
}

func check(user *models.User) Match {
	switch {
	case !user.IsStaff():
		return Match{User: user, Refused: "Single sign-on is for staff. Sign in to the portal with your password."}
	case user.IsServiceAccount():
		return Match{User: user, Refused: "That account can't sign in."}
	case !user.IsActive():
		return Match{User: user, Refused: "This account is deactivated. Ask an owner to reactivate it."}
	}

	return Match{User: user}
}

// Unlink forgets the provider account a staff account is linked to, so their next provider
// sign-in matches them by email again, such as after their provider account was recreated.
func Unlink(ctx context.Context, user *models.User) error {
	return model.Update(ctx, user, db.Values{"sso_subject": nil})
}
