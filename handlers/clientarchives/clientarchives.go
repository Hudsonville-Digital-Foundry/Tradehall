// Package clientarchives archives clients that are no longer active and restores them.
package clientarchives

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
)

// Store archives the client, with its sub-brands.
func Store(r *web.Request) *web.Response {
	client, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := core.ArchiveClient(r, models.CurrentUser(r), &client); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Archived "+client.Name+".")

	return web.Back()
}

// Destroy restores the archived client, with the sub-brands archived along with it.
func Destroy(r *web.Request) *web.Response {
	client, err := manageable(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := core.RestoreClient(r, models.CurrentUser(r), &client); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Restored "+client.Name+".")

	return web.Back()
}

func manageable(r *web.Request) (models.Client, error) {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.manage"); err != nil {
		return models.Client{}, err
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return client, err
	}

	return client, access.AuthorizeClientRecord(r, user, client, "clients.manage")
}
