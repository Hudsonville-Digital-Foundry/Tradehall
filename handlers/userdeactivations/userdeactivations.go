package userdeactivations

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/models"
	"tradehall/handlers/users"
)

// Store deactivates an account. Replacing the password signs it out of every session and
// "remember me" cookie at once, and the login form turns it away from then on.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := users.Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if account.ID == user.ID {
		inertia.Flash(r, "toast", "You can't deactivate your own account.")

		return web.Back()
	}

	password, err := hash.Make(r, str.Random(48))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &account, db.Values{"deactivated_at": date.Now(r), "password": password}); err != nil {
		return web.Fail(err)
	}
	if err := users.Audit(r, "user.deactivated", "Deactivated "+account.Name, account, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", account.Name+" can no longer sign in.")

	return web.Back()
}

// Destroy reactivates an account and emails a fresh invitation, since its old password is gone.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := users.Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &account, db.Values{"deactivated_at": nil}); err != nil {
		return web.Fail(err)
	}
	if err := users.Audit(r, "user.reactivated", "Reactivated "+account.Name, account, nil); err != nil {
		return web.Fail(err)
	}
	if err := actions.SendInvitation(r, &account, user); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", account.Name+" is active again. We emailed them a link to choose a password.")

	return web.Back()
}
