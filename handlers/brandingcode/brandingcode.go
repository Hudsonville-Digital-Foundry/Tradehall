package brandingcode

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/models"
)

type CodeForm struct {
	CSS          *string `json:"css"`
	Head         *string `json:"head"`
	BodyEnd      *string `json:"body_end"`
	PortalHeader *string `json:"portal_header"`
	PortalFooter *string `json:"portal_footer"`
	LoginFooter  *string `json:"login_footer"`
	OnStaffPages bool    `json:"on_staff_pages"`
}

func (f *CodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CSS, rule.Max(100_000)),
		rule.Field(&f.Head, rule.Max(100_000)),
		rule.Field(&f.BodyEnd, rule.Max(100_000)),
		rule.Field(&f.PortalHeader, rule.Max(20_000)),
		rule.Field(&f.PortalFooter, rule.Max(20_000)),
		rule.Field(&f.LoginFooter, rule.Max(20_000)),
	)
}

func Edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.BrandingCode); err != nil {
		return web.Fail(err)
	}

	code, err := branding.CurrentCode(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/CustomCode", inertia.Props{
		"code":      code,
		"safe_mode": branding.SafeMode(),
	})
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.BrandingCode); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[CodeForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = branding.SaveCode(r, branding.Code{
		CSS:          text(form.CSS),
		Head:         text(form.Head),
		BodyEnd:      text(form.BodyEnd),
		PortalHeader: text(form.PortalHeader),
		PortalFooter: text(form.PortalFooter),
		LoginFooter:  text(form.LoginFooter),
		OnStaffPages: form.OnStaffPages,
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Custom code saved. Reload a page to see it.")

	return web.Redirect("/settings/branding/code")
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
