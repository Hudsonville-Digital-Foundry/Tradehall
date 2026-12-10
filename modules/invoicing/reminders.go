package invoicing

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/activity"
	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/core/settings"
)

const remindersKey = "invoicing.reminders"

// ReminderOptions are what an owner changes in Settings > Invoicing. While a payment provider
// delivers invoices (see Courier), it sends its own reminders and these don't go out.
type ReminderOptions struct {
	Enabled bool `json:"enabled"`
	// BeforeDue are the days before the due date a "coming due" reminder goes out, such as 3.
	BeforeDue []int `json:"before_due"`
	// AfterDue are the days past the due date an overdue reminder goes out, such as 1, 7, and 14.
	AfterDue []int `json:"after_due"`
}

func defaultReminderOptions() ReminderOptions {
	return ReminderOptions{Enabled: true, BeforeDue: []int{3}, AfterDue: []int{1, 7, 14, 30}}
}

func currentReminderOptions(ctx context.Context) (ReminderOptions, error) {
	stored, ok, err := settings.Get[ReminderOptions](ctx, remindersKey)
	if err != nil || !ok {
		return defaultReminderOptions(), err
	}
	if stored.BeforeDue == nil {
		stored.BeforeDue = []int{}
	}
	if stored.AfterDue == nil {
		stored.AfterDue = []int{}
	}

	return stored, nil
}

// Reminder is a reminder sent for an invoice. Days is from the due date: negative before it,
// positive after.
type Reminder struct {
	ID        int64     `json:"id"`
	InvoiceID int64     `json:"invoice_id"`
	Days      int       `json:"days"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Reminder) TableName() string { return "invoice_reminders" }

func createInvoiceRemindersTable(ctx context.Context) error {
	return schema.Create(ctx, "invoice_reminders", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("invoice_id").Constrained().CascadeOnDelete()
		table.Integer("days")
		table.Timestamps()

		table.Unique("invoice_id", "days")
	})
}

// InvoiceOverdue is dispatched the first time an invoice's overdue reminder goes out, and again
// for each later one. It fires whether or not a payment provider sends the email.
type InvoiceOverdue struct {
	Invoice     Invoice
	DaysOverdue int
}

// Remind emails each open invoice's contacts once for every reminder day it crosses: before the
// due date, then after it. An invoice first seen 10 days late gets the 7 day reminder, not every
// earlier one. Overdue reminders dispatch InvoiceOverdue even while a payment provider sends the
// emails, so automations and agents still hear about it. Returns how many emails went out.
func Remind(ctx context.Context) (int, error) {
	options, err := currentReminderOptions(ctx)
	if err != nil {
		return 0, err
	}
	thresholds := []int{}
	for _, days := range options.BeforeDue {
		thresholds = append(thresholds, -days)
	}
	thresholds = append(thresholds, options.AfterDue...)
	slices.Sort(thresholds)
	thresholds = slices.Compact(thresholds)
	emails := options.Enabled && !couriered(ctx)

	invoices, err := model.Query[Invoice]().WhereEq("status", Open).OrderBy("due_on").Get(ctx)
	if err != nil {
		return 0, err
	}

	today := date.Today(ctx)
	sent := 0
	for _, invoice := range invoices {
		if invoice.Balance().Sign() <= 0 {
			continue
		}
		late := invoice.DueOn.DaysUntil(today)
		threshold, ok := latestCrossed(thresholds, late)
		// A coming-due reminder dated before the invoice was issued would arrive with the invoice.
		if !ok || (threshold < 0 && !invoice.IssuedOn.Before(invoice.DueOn.AddDays(threshold))) {
			continue
		}

		first, err := rememberReminder(ctx, invoice, threshold)
		if err != nil || !first {
			if err != nil {
				return sent, err
			}
			continue
		}
		if threshold > 0 {
			if err := event.Dispatch(ctx, InvoiceOverdue{Invoice: invoice, DaysOverdue: late}); err != nil {
				return sent, err
			}
		}
		if !emails {
			continue
		}
		if err := emailReminder(ctx, invoice, late); err != nil {
			return sent, err
		}
		sent++
	}

	return sent, nil
}

// latestCrossed is the largest threshold at or before days.
func latestCrossed(thresholds []int, days int) (int, bool) {
	found, ok := 0, false
	for _, t := range thresholds {
		if t <= days {
			found, ok = t, true
		}
	}

	return found, ok
}

func rememberReminder(ctx context.Context, invoice Invoice, days int) (bool, error) {
	exists, err := model.Query[Reminder]().WhereEq("invoice_id", invoice.ID).WhereEq("days", days).Exists(ctx)
	if err != nil || exists {
		return false, err
	}
	err = model.Create(ctx, &Reminder{InvoiceID: invoice.ID, Days: days})
	if db.IsUniqueViolation(err) {
		return false, nil
	}

	return err == nil, err
}

func emailReminder(ctx context.Context, invoice Invoice, late int) error {
	recipients, err := models.BillingRecipients(ctx, invoice.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}

	err = mail.To(recipients...).Queue(ctx, ReminderMail{
		InvoiceID: invoice.ID,
		Business:  config.From(ctx).App.Name,
		Number:    invoice.Number,
		Balance:   invoice.Balance().Round(2).String(),
		DueOn:     invoice.DueOn.String(),
		Late:      late,
		URL:       portalURL(ctx, invoice),
	})
	if err != nil {
		return err
	}

	description := fmt.Sprintf("Reminder sent for %s, due %s", invoice.Number, invoice.DueOn)
	if late > 0 {
		description = fmt.Sprintf("Overdue reminder sent for %s, %d days late", invoice.Number, late)
	}
	_, err = activity.Record(ctx, activity.Entry{
		ClientID:    invoice.ClientID,
		Module:      "invoicing",
		Description: description,
		URL:         invoicePath(invoice),
	})

	return err
}

// ReminderMail asks a client to pay an invoice that is coming due or overdue.
type ReminderMail struct {
	InvoiceID int64
	Business  string
	Number    string
	Balance   string
	DueOn     string
	// Late is days past the due date, or zero and below while it isn't due yet.
	Late int
	URL  string
}

func (m ReminderMail) Build() mail.Message {
	subject := fmt.Sprintf("Invoice %s from %s is due %s", m.Number, m.Business, m.DueOn)
	if m.Late > 0 {
		subject = fmt.Sprintf("Invoice %s from %s is overdue", m.Number, m.Business)
	}

	return mailers.Track(mail.Message{Subject: subject, View: "invoicing::mail.reminder", Data: m}, TrackedInvoice, m.InvoiceID)
}

type remindCommand struct{}

func (*remindCommand) Name() string { return "invoicing:remind" }
func (*remindCommand) Description() string {
	return "Email reminders for invoices coming due or overdue"
}

func (*remindCommand) Run(ctx context.Context, out *console.Console) error {
	sent, err := Remind(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Sent %d invoice reminders.", sent))

	return nil
}
