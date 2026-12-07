package demo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/gabriel-vasile/mimetype"
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"tradehall/core/files"
)

const uploadsOff = "Uploads are switched off in this demo."

// uploadsOff reports whether visitors may upload nothing at all.
func (c Config) uploadsOff() bool {
	return c.UploadFiles <= 0 || c.UploadsPerHour <= 0
}

// uploadTypes are the files a demo keeps: pictures, PDFs, and plain text, which the moderator can
// read.
var uploadTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf", "text/plain", "text/csv"}

// checkUpload runs before every upload is written. It's the one place every module's files pass.
// It checks only what a signed-in visitor saves: the demo data's own files are written by the
// seeders, with nobody signed in.
func (d *Demo) checkUpload(ctx context.Context, _ string, contents []byte) error {
	if auth.ID(ctx) == "" {
		return nil
	}
	if d.config.uploadsOff() {
		return uploadRefused(uploadsOff)
	}
	if int64(len(contents)) > d.config.UploadBytes {
		return uploadRefused(fmt.Sprintf("Files in the demo can be at most %d KB.", d.config.UploadBytes>>10))
	}

	contentType, _, _ := strings.Cut(mimetype.Detect(contents).String(), ";")
	if !slices.Contains(uploadTypes, contentType) {
		return uploadRefused("The demo takes pictures (PNG, JPEG, GIF, WebP), PDFs, and plain text files.")
	}

	kept, err := uploadCount(ctx)
	if err != nil {
		return err
	}
	if kept >= d.config.UploadFiles {
		return uploadRefused("The demo has all the files it can hold until it next starts over.")
	}

	verdict, err := d.moderator.File(ctx, contentType, contents)
	if err != nil {
		if errors.Is(err, ErrModerationLimit) || errors.Is(err, ErrModerationUnavailable) {
			return uploadRefused(sentence(err))
		}
		return err
	}
	if !verdict.Allowed {
		return uploadRefused(verdict.Reason)
	}

	return nil
}

func uploadRefused(reason string) error {
	return &web.InputError{Fields: validation.Errors{{Field: "demo", Messages: []string{reason}}}}
}

func uploadCount(ctx context.Context) (int, error) {
	disk, err := files.Uploads(ctx)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, err := range disk.AllFiles(ctx, "") {
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}
