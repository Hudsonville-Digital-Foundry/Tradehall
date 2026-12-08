package invoicing

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/settings"
)

func editSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageInvoices); err != nil {
		return web.Fail(err)
	}

	options, err := currentReminderOptions(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Invoicing/Settings", inertia.Props{
		"reminders": options,
		// A payment provider that delivers invoices sends its own reminders.
		"provider_sends": couriered(r),
	})
}

type ReminderForm struct {
	Enabled   bool  `json:"enabled"`
	BeforeDue []int `json:"before_due"`
	AfterDue  []int `json:"after_due"`
}

func (f *ReminderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.BeforeDue, rule.Max(5), rule.Each(rule.Between(1, 60))),
		rule.Field(&f.AfterDue, rule.Max(8), rule.Each(rule.Between(1, 365))),
	)
}

func updateSettings(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageInvoices); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ReminderForm]()
	if err != nil {
		return web.Fail(err)
	}
	err = settings.Put(r, remindersKey, ReminderOptions{Enabled: form.Enabled, BeforeDue: form.BeforeDue, AfterDue: form.AfterDue})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Invoice reminders saved.")

	return web.Back()
}
