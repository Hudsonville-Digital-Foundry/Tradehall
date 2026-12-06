// Package emailtests sends a test email from the Email settings page, with the settings on the
// page, before they're saved.
package emailtests

import (
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/handlers/email"
)

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, access.Email); err != nil {
		return web.Fail(err)
	}

	current, err := mailers.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	brand, err := branding.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	to := mail.Address{Name: user.Name, Email: user.Email}

	s := current
	if !current.FromEnv {
		form, err := r.Validate[email.Form]()
		if err != nil {
			return web.Fail(err)
		}
		s = form.Settings(current)
	}

	test, err := mailers.TestEmail(s, to, brand.Name)
	if err != nil {
		return web.Fail(err)
	}
	if current.FromEnv {
		err = mail.To(to).Send(r, mail.Message{Subject: test.Subject, Text: test.Text})
	} else {
		err = s.Transport().Send(r, test)
	}
	if err != nil {
		var errs validation.Errors
		errs.Add("test", "The test email didn't send: "+err.Error())
		return web.Fail(&web.InputError{Fields: errs})
	}

	if s.Mailer == mailers.Log {
		inertia.Flash(r, "toast", "The log mailer wrote the test email to Tradehall's log. Pick SMTP or SendGrid to send real email.")
	} else {
		inertia.Flash(r, "toast", "Sent a test email to "+user.Email+".")
	}

	return web.Back()
}
