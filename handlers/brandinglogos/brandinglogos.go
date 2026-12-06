package brandinglogos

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

// LogoForm refuses SVG (rule.Image does): it can carry scripts, and the logo is served from this
// site's own origin.
type LogoForm struct {
	Logo *web.Upload `json:"logo"`
}

func (f *LogoForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Logo, rule.Required, rule.Image, rule.Max(512)))
}

// Show serves the logo to anyone, since the login page shows it.
func Show(r *web.Request) *web.Response {
	contentType, data, found, err := branding.Logo(r)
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

	form, err := r.Validate[LogoForm]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := form.Logo.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return web.Fail(err)
	}

	if err := branding.StoreLogo(r, http.DetectContentType(data), data); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Logo uploaded.")

	return web.Redirect("/settings/branding")
}

func Destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Branding); err != nil {
		return web.Fail(err)
	}

	if err := branding.RemoveLogo(r); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Logo removed.")

	return web.Redirect("/settings/branding")
}
