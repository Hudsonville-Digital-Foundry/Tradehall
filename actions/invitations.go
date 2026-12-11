// Package actions holds the shell's domain operations that several handlers share.
package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"

	"tradehall/core/branding"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/mails"
)

// Invitations let a new staff member or client contact choose their own password. The link lasts
// a week, longer than a password reset's hour, because people don't always open a welcome email
// right away.
const invitationLifetime = 7 * 24 * time.Hour

// SendInvitation emails the user a fresh link, which replaces any earlier one.
func SendInvitation(ctx context.Context, user, invitedBy *models.User) error {
	token := str.Random(48)

	previous, found, err := cache.Pull[string](ctx, latestInvitationKey(user.ID))
	if err != nil {
		return err
	}
	if found {
		if err := cache.Forget(ctx, invitationKey(previous)); err != nil {
			return err
		}
	}

	if err := cache.Put(ctx, invitationKey(token), user.ID, invitationLifetime); err != nil {
		return err
	}
	if err := cache.Put(ctx, latestInvitationKey(user.ID), token, invitationLifetime); err != nil {
		return err
	}

	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}

	return mail.To(user).Queue(ctx, mails.Invitation{
		Name:      user.Name,
		Business:  brand.Name,
		InvitedBy: invitedBy.Name,
		URL:       urls.To(ctx, "/invitations/"+token),
	})
}

// Invitee is the active user an invitation token belongs to, or nil.
func Invitee(ctx context.Context, token string) (*models.User, error) {
	userID, found, err := cache.Get[int64](ctx, invitationKey(token))
	if err != nil || !found {
		return nil, err
	}

	user, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !user.IsActive() {
		return nil, nil
	}

	return &user, nil
}

// AcceptInvitation sets the invitee's password and uses up the token.
func AcceptInvitation(ctx context.Context, user *models.User, token, hashedPassword string) error {
	err := model.Update(ctx, user, db.Values{"password": hashedPassword, "email_verified_at": date.Now(ctx)})
	if err != nil {
		return err
	}

	if err := cache.Forget(ctx, invitationKey(token)); err != nil {
		return err
	}

	if err := cache.Forget(ctx, latestInvitationKey(user.ID)); err != nil {
		return err
	}
	if user.IsStaff() {
		return nil
	}

	return catalog.Publish(ctx, "core.contact_joined", user.ClientID, map[string]any{
		"contact": map[string]any{"id": user.ID, "name": user.Name, "email": user.Email},
	})
}

// ForgetInvitation retires the user's waiting invitation link, once they signed in another way.
func ForgetInvitation(ctx context.Context, user *models.User) error {
	token, found, err := cache.Pull[string](ctx, latestInvitationKey(user.ID))
	if err != nil || !found {
		return err
	}

	return cache.Forget(ctx, invitationKey(token))
}

func invitationKey(token string) string {
	return "invitation:" + token
}

func latestInvitationKey(userID int64) string {
	return fmt.Sprintf("invitation:user:%d", userID)
}
