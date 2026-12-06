// Package backupschedules saves when backups run, where they go, and how many to keep.
package backupschedules

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/backups"
	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
)

type ScheduleForm struct {
	Enabled   bool              `json:"enabled"`
	Frequency backups.Frequency `json:"frequency"`
	Hour      int               `json:"hour"`
	Keep      int               `json:"keep"`
	Location  files.Location    `json:"location"`
}

func (f *ScheduleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Frequency, rule.Required, rule.In(backups.Frequencies...)),
		rule.Field(&f.Hour, rule.Min(0), rule.Max(23)),
		rule.Field(&f.Keep, rule.Required, rule.Min(1), rule.Max(365)),
		rule.Field(&f.Location, rule.Required, rule.In(files.Local, files.Bucket)),
	)
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ScheduleForm]()
	if err != nil {
		return web.Fail(err)
	}

	if form.Location == files.Bucket {
		current, err := files.Current(r)
		if err != nil {
			return web.Fail(err)
		}
		if !current.Bucket.Configured() {
			var invalid validation.Errors
			invalid.Add("location", "Set up a bucket on the File storage page first.")
			return web.Fail(&web.InputError{Fields: invalid})
		}
	}

	err = backups.SaveSchedule(r, backups.Schedule{
		Enabled:   form.Enabled,
		Frequency: form.Frequency,
		Hour:      form.Hour,
		Keep:      form.Keep,
		Location:  form.Location,
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Backup schedule saved.")

	return web.Redirect("/settings/backups")
}
