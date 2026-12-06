// Package backups is the Backups settings page: the backups there are, recent runs, and backing
// up now. Downloading a backup hands over every record, so it needs the storage permission.
package backups

import (
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	corebackups "tradehall/backups"
	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
)

func Index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return web.Fail(err)
	}

	schedule, err := corebackups.CurrentSchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	storage, err := files.Current(r)
	if err != nil {
		return web.Fail(err)
	}

	list, err := corebackups.List(r, files.Local)
	if err != nil {
		return web.Fail(err)
	}
	var bucketError *string
	if storage.Bucket.Configured() {
		inBucket, err := corebackups.List(r, files.Bucket)
		if err != nil {
			message := err.Error()
			bucketError = &message
		}
		list = append(list, inBucket...)
	}
	if list == nil {
		list = []corebackups.Backup{}
	}
	slices.SortFunc(list, func(a, b corebackups.Backup) int { return b.CreatedAt.Compare(a.CreatedAt) })

	runs, err := model.Query[corebackups.Run]().OrderByDesc("started_at").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	health, err := corebackups.CurrentHealth(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Backups", inertia.Props{
		"schedule":          schedule,
		"frequencies":       corebackups.Frequencies,
		"bucket_configured": storage.Bucket.Configured(),
		"backups":           list,
		"bucket_error":      bucketError,
		"runs":              runs,
		"health":            health,
	})
}

// Store backs up now.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Storage); err != nil {
		return web.Fail(err)
	}

	schedule, err := corebackups.CurrentSchedule(r)
	if err != nil {
		return web.Fail(err)
	}

	_, err = corebackups.Start(r, corebackups.Manual, schedule.Location, &user.ID)
	if errors.Is(err, corebackups.ErrRunning) {
		return web.Fail(&web.Error{Status: http.StatusConflict, Message: "A backup is already running."})
	}
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Backing up the database. It shows below when it's done.")

	return web.Redirect("/settings/backups")
}

// Show downloads a backup.
func Show(r *web.Request) *web.Response {
	disk, name, failed := backup(r)
	if failed != nil {
		return failed
	}

	return disk.Download(r, name, name)
}

func Destroy(r *web.Request) *web.Response {
	disk, name, failed := backup(r)
	if failed != nil {
		return failed
	}

	if err := disk.Delete(r, name); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Backup deleted.")

	return web.Redirect("/settings/backups")
}

func backup(r *web.Request) (*files.Disk, string, *web.Response) {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return nil, "", web.Fail(err)
	}

	location, name := files.Location(r.PathValue("location")), r.PathValue("name")
	if !location.Valid() || !corebackups.ValidName(name) {
		return nil, "", web.Abort(http.StatusNotFound)
	}

	disk, err := files.Backups(r, location)
	if err != nil {
		return nil, "", web.Abort(http.StatusNotFound)
	}

	return disk, name, nil
}
