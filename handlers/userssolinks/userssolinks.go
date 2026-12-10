// Package userssolinks unlinks a staff account from the single sign-on provider account it was
// matched to.
package userssolinks

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/sso"
	"tradehall/handlers/users"
)

// Destroy unlinks the account, for someone whose provider account was recreated or who was linked
// to the wrong one. Their next provider sign-in matches them by email again.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	account, err := users.Manageable(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if account.SSOSubject == nil {
		return web.Back()
	}

	if err := sso.Unlink(r, &account); err != nil {
		return web.Fail(err)
	}
	if err := users.Audit(r, "user.sso_unlinked", "Unlinked "+account.Name+" from single sign-on", account, nil); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", account.Name+" is unlinked. Their next single sign-on matches them by email again.")

	return web.Back()
}
