package brandingfavicons

import (
	"io"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/models"
)

// FaviconForm refuses SVG and ICO (rule.Image does); every current browser shows a PNG favicon.
type FaviconForm struct {
	Favicon *web.Upload `json:"favicon"`
}

func (f *FaviconForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Favicon, rule.Required, rule.Image, rule.Max(256)))
}

func Show(r *web.Request) *web.Response {
	contentType, data, found, err := branding.Favicon(r)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {contentType},
			"Cache-Control":          {"public, max-age=31536000, immutable"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: data,
	}
}

func Store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[FaviconForm]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := form.Favicon.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return web.Fail(err)
	}

	if err := branding.StoreFavicon(r, http.DetectContentType(data), data); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Favicon uploaded.")

	return inertia.Location("/settings/branding")
}

func Destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	if err := branding.RemoveFavicon(r); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Favicon removed.")

	return inertia.Location("/settings/branding")
}
