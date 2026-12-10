package userinvitations

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/models"
	"tradehall/handlers/users"
)

// Store sends a new invitation, which also works as a password reset an admin starts.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := users.Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if !account.IsActive() {
		inertia.Flash(r, "toast", "Reactivate the account first.")

		return web.Back()
	}

	if err := actions.SendInvitation(r, &account, user); err != nil {
		return web.Fail(err)
	}
	if err := users.Audit(r, "user.password_link_sent", "Emailed "+account.Name+" a link to choose a password", account, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Sent "+account.Email+" a link to choose a password.")

	return web.Back()
}
