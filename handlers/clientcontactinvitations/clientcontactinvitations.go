package clientcontactinvitations

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/handlers/clientcontacts"
)

// Store emails a contact with portal access a fresh link to choose a password.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Users); err != nil {
		return web.Fail(err)
	}
	contact, err := clientcontacts.Find(r, "clients.view")
	if err != nil {
		return web.Fail(err)
	}
	if !contact.HasPortal() {
		inertia.Flash(r, "toast", "Turn on portal access first.")

		return web.Back()
	}

	if err := actions.SendInvitation(r, contact.User, user); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sent "+contact.User.Email+" a new invitation.")

	return web.Back()
}
