// Package storage is the File storage settings page: the bucket, and where uploads go.
package storage

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
)

// BucketForm is the bucket's settings. An empty secret keeps the saved one.
type BucketForm struct {
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	PathStyle       bool   `json:"path_style"`
	Prefix          string `json:"prefix"`
}

func (f *BucketForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Max(255), rule.When(f.Endpoint != "", rule.URL)),
		rule.Field(&f.Region, rule.Max(64)),
		rule.Field(&f.Bucket, rule.Max(255)),
		rule.Field(&f.AccessKeyID, rule.Max(255), rule.When(f.Bucket != "", rule.Required)),
		rule.Field(&f.SecretAccessKey, rule.Max(255)),
		rule.Field(&f.Prefix, rule.Max(100)),
	)
}

func (f BucketForm) Settings() files.BucketSettings {
	return files.BucketSettings{
		Endpoint:        strings.TrimRight(strings.TrimSpace(f.Endpoint), "/"),
		Region:          strings.TrimSpace(f.Region),
		Name:            strings.TrimSpace(f.Bucket),
		AccessKeyID:     strings.TrimSpace(f.AccessKeyID),
		SecretAccessKey: strings.TrimSpace(f.SecretAccessKey),
		PathStyle:       f.PathStyle,
		Prefix:          f.Prefix,
	}
}

type StorageForm struct {
	BucketForm
	Uploads files.Location `json:"uploads"`
}

func (f *StorageForm) Rules() validation.Rules {
	b := &f.BucketForm

	return validation.For(f,
		rule.Field(&b.Endpoint, rule.Max(255), rule.When(b.Endpoint != "", rule.URL)),
		rule.Field(&b.Region, rule.Max(64)),
		rule.Field(&b.Bucket, rule.Max(255)),
		rule.Field(&b.AccessKeyID, rule.Max(255), rule.When(b.Bucket != "", rule.Required)),
		rule.Field(&b.SecretAccessKey, rule.Max(255)),
		rule.Field(&b.Prefix, rule.Max(100)),
		rule.Field(&f.Uploads, rule.Required, rule.In(files.Local, files.Bucket)),
	)
}

func Edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return web.Fail(err)
	}

	current, err := files.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	local, err := files.LocalUploadCount(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Storage", inertia.Props{
		"settings":      current,
		"local_uploads": local,
	})
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[StorageForm]()
	if err != nil {
		return web.Fail(err)
	}

	current, err := files.Current(r)
	if err != nil {
		return web.Fail(err)
	}

	bucket := form.Settings()
	if current.BucketFromEnv {
		bucket = current.Bucket
	}
	if form.Uploads == files.Bucket && !bucket.Configured() {
		var invalid validation.Errors
		invalid.Add("uploads", "Set up a bucket before keeping uploads in one.")
		return web.Fail(&web.InputError{Fields: invalid})
	}

	if !current.BucketFromEnv && bucket.Configured() {
		changed := bucket.Endpoint != current.Bucket.Endpoint || bucket.Name != current.Bucket.Name ||
			bucket.AccessKeyID != current.Bucket.AccessKeyID || bucket.SecretAccessKey != "" ||
			bucket.Region != current.Bucket.Region || bucket.PathStyle != current.Bucket.PathStyle
		if changed {
			test := bucket
			if test.SecretAccessKey == "" && test.AccessKeyID == current.Bucket.AccessKeyID {
				test.SecretAccessKey = current.Bucket.SecretAccessKey
			}
			if err := files.TestBucket(r, test); err != nil {
				var invalid validation.Errors
				invalid.Add("bucket", "Couldn't use the bucket, so nothing was saved: "+err.Error())
				return web.Fail(&web.InputError{Fields: invalid})
			}
		}
	}

	if err := files.Save(r, form.Uploads, bucket); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "File storage saved.")

	return web.Redirect("/settings/storage")
}
