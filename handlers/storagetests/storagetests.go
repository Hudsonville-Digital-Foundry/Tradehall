// Package storagetests checks the bucket settings on the File storage page work, before saving.
package storagetests

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/files"
	"tradehall/core/models"
	"tradehall/handlers/storage"
)

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Storage); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[storage.BucketForm]()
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
	} else if bucket.SecretAccessKey == "" && bucket.AccessKeyID == current.Bucket.AccessKeyID {
		bucket.SecretAccessKey = current.Bucket.SecretAccessKey
	}

	if !bucket.Configured() {
		var invalid validation.Errors
		invalid.Add("bucket", "Enter the bucket's name.")
		return web.Fail(&web.InputError{Fields: invalid})
	}

	if err := files.TestBucket(r, bucket); err != nil {
		var invalid validation.Errors
		invalid.Add("bucket", "The test failed: "+err.Error())
		return web.Fail(&web.InputError{Fields: invalid})
	}

	inertia.Flash(r, "toast", "Tradehall wrote, read, and deleted a test file in the bucket.")

	return web.Back()
}
