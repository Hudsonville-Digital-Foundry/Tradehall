package files

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"slices"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"go.laravel.com/storage"
	"go.laravel.com/web"
)

// ImageTypes are the pictures Tradehall shows inline and can shrink.
var ImageTypes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

// IsImage reports whether a file of this type is one of ImageTypes.
func IsImage(contentType string) bool { return slices.Contains(ImageTypes, contentType) }

// ThumbnailSize is the longest side of a thumbnail, big enough for a sharp 160px tile on a
// high-density screen.
const ThumbnailSize = 480

// maxPixels refuses pictures that would take too much memory to decode on a small server, about
// 160 MB at four bytes a pixel.
const maxPixels = 40_000_000

// ErrImageTooLarge is returned for a picture over maxPixels.
var ErrImageTooLarge = errors.New("files: the image is too large to shrink")

// shrinking bounds how many pictures are decoded at once, since each can take a lot of memory.
var shrinking = make(chan struct{}, 2)

// Shrink returns the picture as a JPEG no longer than longest on either side, turned upright
// when the camera recorded it sideways. A picture already small enough is still re-encoded, so
// the result is always a JPEG.
func Shrink(ctx context.Context, data []byte, longest int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, ErrImageTooLarge
	}

	select {
	case shrinking <- struct{}{}:
		defer func() { <-shrinking }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	orientation := exifOrientation(data)
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if orientation >= 5 {
		w, h = h, w
	}
	if w > longest || h > longest {
		if w >= h {
			w, h = longest, max(1, h*longest/w)
		} else {
			w, h = max(1, w*longest/h), longest
		}
	}

	// Scale first in the stored orientation, then turn: scaling is the slow part, and it's the
	// same work either way.
	sw, sh := w, h
	if orientation >= 5 {
		sw, sh = h, w
	}
	scaled := image.NewRGBA(image.Rect(0, 0, sw, sh))
	// A transparent background would turn black as a JPEG.
	draw.Draw(scaled, scaled.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, bounds, draw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, orient(scaled, orientation), &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// orient turns an image upright for an EXIF orientation from 1 to 8.
func orient(src *image.RGBA, orientation int) image.Image {
	if orientation < 2 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.SetRGBA(dx, dy, src.RGBAAt(x, y))
		}
	}

	return dst
}

// exifOrientation reads a JPEG's EXIF orientation, or 1 (upright) when there is none.
func exifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[i+2:]))
		end := i + 2 + size
		if size < 2 || end > len(data) {
			return 1
		}
		segment := data[i+4 : end]
		if marker == 0xE1 && len(segment) > 14 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		i = end
	}

	return 1
}

func tiffOrientation(tiff []byte) int {
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd+2 > len(tiff) {
		return 1
	}
	count := int(order.Uint16(tiff[ifd:]))
	for n := range count {
		entry := ifd + 2 + n*12
		if entry+12 > len(tiff) {
			return 1
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			value := int(order.Uint16(tiff[entry+8:]))
			if value >= 1 && value <= 8 {
				return value
			}
			return 1
		}
	}

	return 1
}

// Thumbnail answers with a small JPEG of the picture at p, made the first time it's asked for
// and kept beside it. A picture that can't be shrunk, such as one too large to decode, is shown
// as it is. Only call it for files whose type IsImage.
func (d *Disk) Thumbnail(r *web.Request, p, contentType string) *web.Response {
	thumb := p + ".thumb.jpg"
	if _, err := d.disk.Stat(r, d.path(thumb)); err == nil {
		return d.showThumbnail(r, thumb)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return web.Fail(err)
	}

	original, err := d.Get(r, p)
	if errors.Is(err, fs.ErrNotExist) {
		return web.Abort(404)
	} else if err != nil {
		return web.Fail(err)
	}
	small, err := Shrink(r, original, ThumbnailSize)
	if err != nil {
		return d.Show(r, p, contentType)
	}
	// Written past CheckUpload: it's made from an upload that already passed.
	if err := d.disk.Put(r, d.path(thumb), small); err != nil {
		return web.Fail(fmt.Errorf("files: saving a thumbnail: %w", err))
	}

	return d.showThumbnail(r, thumb)
}

func (d *Disk) showThumbnail(r *web.Request, thumb string) *web.Response {
	res := web.DiskFile(d.disk, d.path(thumb))
	res.Header.Set("Content-Type", "image/jpeg")
	res.Header.Set("Cache-Control", "private, max-age=604800, immutable")

	return res
}

// Get reads a whole file, looking in the storage volume for uploads kept there before a switch
// to the bucket.
func (d *Disk) Get(ctx context.Context, p string) ([]byte, error) {
	data, err := d.disk.Get(ctx, d.path(p))
	if errors.Is(err, fs.ErrNotExist) && d.fallsBack() {
		return storage.Use(UploadsDisk).Get(ctx, p)
	}

	return data, err
}
