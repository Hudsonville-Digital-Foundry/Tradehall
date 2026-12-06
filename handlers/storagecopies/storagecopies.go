// Package storagecopies copies uploads from the storage volume to the bucket, after the switch.
package storagecopies

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"tradehall/backups"
	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
)

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return web.Fail(err)
	}

	current, err := files.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	if current.Uploads != files.Bucket {
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: "Uploads aren't kept in the bucket."})
	}

	if _, err := queue.Dispatch(r, backups.CopyUploads{}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Copying uploads to the bucket. Files keep opening from the storage volume until they're copied.")

	return web.Redirect("/settings/storage")
}
