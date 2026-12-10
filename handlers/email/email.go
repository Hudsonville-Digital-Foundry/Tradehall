// Package email is the Email settings page: which mailer sends Tradehall's email, and as whom.
package email

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/models"
)

// Form is the page's settings. An empty password keeps the saved one. The SendGrid API key is set
// on Settings > Integrations.
type Form struct {
	Mailer      string `json:"mailer"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	Encryption  string `json:"encryption"`
	FromAddress string `json:"from_address"`
	FromName    string `json:"from_name"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Mailer, rule.Required, rule.In(mailers.Log, mailers.SMTP, mailers.SendGrid)),
		rule.Field(&f.Host, rule.Max(255), rule.When(f.Mailer == mailers.SMTP, rule.Required)),
		rule.Field(&f.Port, rule.When(f.Port != 0, rule.Between(1, 65535))),
		rule.Field(&f.Username, rule.Max(255)),
		rule.Field(&f.Password, rule.Max(1000)),
		rule.Field(&f.Encryption, rule.In("", "auto", string(mailers.TLS), string(mailers.StartTLS), string(mailers.None))),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.FromName, rule.Max(100)),
	)
}

// Settings returns the form's settings, with the saved SendGrid key, and the saved password when
// the form leaves it empty and still points at the same account.
func (f Form) Settings(saved mailers.Settings) mailers.Settings {
	encryption := mailers.Encryption(f.Encryption)
	if encryption == "auto" {
		encryption = mailers.Auto
	}
	s := mailers.Settings{
		Mailer: f.Mailer,
		SMTP: mailers.SMTPSettings{
			Host:       strings.TrimSpace(f.Host),
			Port:       f.Port,
			Username:   strings.TrimSpace(f.Username),
			Password:   f.Password,
			Encryption: encryption,
		},
		SendGridKey: saved.SendGridKey,
		FromAddress: strings.TrimSpace(f.FromAddress),
		FromName:    strings.TrimSpace(f.FromName),
	}
	if s.SMTP.Password == "" && s.SMTP.Host == saved.SMTP.Host && s.SMTP.Username == saved.SMTP.Username {
		s.SMTP.Password = saved.SMTP.Password
	}

	return s
}

// Changed reports whether s reaches a different server or account than saved, so it needs
// checking before it's saved.
func Changed(s, saved mailers.Settings) bool {
	switch s.Mailer {
	case mailers.SMTP:
		return saved.Mailer != mailers.SMTP || s.SMTP != saved.SMTP
	case mailers.SendGrid:
		return saved.Mailer != mailers.SendGrid || s.SendGridKey != saved.SendGridKey
	default:
		return false
	}
}

func Edit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Email); err != nil {
		return web.Fail(err)
	}

	current, err := mailers.Current(r)
	if err != nil {
		return web.Fail(err)
	}

	events, err := mailers.CurrentEvents(r)
	if err != nil {
		return web.Fail(err)
	}

	tracking, err := mailers.CurrentTracking(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Email", inertia.Props{
		"settings":  current,
		"events_on": events.PublicKey != "",
		"tracking":  tracking,
	})
}

func Update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), access.Email); err != nil {
		return web.Fail(err)
	}

	current, err := mailers.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	if current.FromEnv {
		return invalid("mailer", "The environment sets MAIL_MAILER, so email can't be changed here.")
	}

	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}

	s := form.Settings(current)
	if s.Mailer == mailers.SendGrid && s.SendGridKey == "" {
		return invalid("mailer", "Connect SendGrid under Settings > Integrations first.")
	}
	if Changed(s, current) {
		if err := s.Check(r); err != nil {
			return invalid("mailer", "Couldn't sign in, so nothing was saved: "+err.Error())
		}
	}

	if err := mailers.Save(r, s); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Email settings saved.")

	return web.Redirect("/settings/email")
}

func invalid(field, message string) *web.Response {
	var errs validation.Errors
	errs.Add(field, message)

	return web.Fail(&web.InputError{Fields: errs})
}
