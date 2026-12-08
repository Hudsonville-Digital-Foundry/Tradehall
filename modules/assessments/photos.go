package assessments

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/gabriel-vasile/mimetype"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"tradehall/core/files"
)

// imageTypes are the photos a checkup keeps, and shows inline.
var imageTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

// ErrNotImage is returned for a photo that isn't one of imageTypes.
var ErrNotImage = errors.New("not a photo")

// NewPhoto is a picture to add to a checkup.
type NewPhoto struct {
	Name    string
	Reader  io.Reader
	ItemKey *string
	Caption *string
}

// AddPhoto stores a picture on the uploads disk and records it on the checkup.
func AddPhoto(ctx context.Context, assessment Assessment, photo NewPhoto) (Photo, error) {
	data, err := io.ReadAll(photo.Reader)
	if err != nil {
		return Photo{}, err
	}
	detected := mimetype.Detect(data)
	contentType := strings.Split(detected.String(), ";")[0]
	if !slices.Contains(imageTypes, contentType) {
		return Photo{}, ErrNotImage
	}
	disk, err := files.Uploads(ctx)
	if err != nil {
		return Photo{}, err
	}
	p := fmt.Sprintf("checkups/%d/%s%s", assessment.ID, strings.ToLower(str.Random(24)), detected.Extension())
	if err := disk.Put(ctx, p, data); err != nil {
		return Photo{}, err
	}
	name := path.Base(strings.ReplaceAll(photo.Name, `\`, "/"))
	if name == "" || name == "." || name == "/" || len(name) > 200 {
		name = "photo" + detected.Extension()
	}
	record := Photo{
		AssessmentID: assessment.ID, ItemKey: photo.ItemKey, Caption: photo.Caption, Name: name,
		ContentType: contentType, Size: int64(len(data)), Path: p,
	}
	if err := model.Create(ctx, &record); err != nil {
		_ = disk.Delete(context.WithoutCancel(ctx), p)
		return Photo{}, err
	}

	return record, nil
}

// DeletePhoto removes a picture and its file.
func DeletePhoto(ctx context.Context, photo Photo) error {
	if err := model.Delete(ctx, &photo); err != nil {
		return err
	}
	disk, err := files.Uploads(ctx)
	if err != nil {
		return err
	}

	return disk.Delete(ctx, photo.Path)
}

// Delete removes a checkup with its answers and photos.
func Delete(ctx context.Context, assessment Assessment) error {
	photos, err := model.Query[Photo]().WhereEq("assessment_id", assessment.ID).Get(ctx)
	if err != nil {
		return err
	}
	if err := model.Delete(ctx, &assessment); err != nil {
		return err
	}
	if len(photos) == 0 {
		return nil
	}
	disk, err := files.Uploads(ctx)
	if err != nil {
		return err
	}
	for _, photo := range photos {
		if err := disk.Delete(ctx, photo.Path); err != nil {
			return err
		}
	}

	return nil
}
