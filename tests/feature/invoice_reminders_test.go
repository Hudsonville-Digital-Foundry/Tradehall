package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"tradehall/core/catalog"
	"tradehall/core/signals"
	"tradehall/modules/invoicing"
	"tradehall/tests"
)

func TestUnpaidInvoicesGetOneReminderPerDayCrossed(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	client := tests.Client(c)
	tests.ContactOf(c, client)
	invoice := issue(t, c, client) // due in 30 days

	remind := func(want int) {
		t.Helper()
		sent, err := invoicing.Remind(c.Context())
		if err != nil {
			t.Fatal(err)
		}
		if sent != want {
			t.Errorf("sent %d reminders, want %d", sent, want)
		}
	}

	remind(0)
	c.Travel(28 * 24 * time.Hour) // 2 days before it's due
	remind(1)
	remind(0)
	mails.AssertQueued[invoicing.ReminderMail](func(m invoicing.ReminderMail, _ mail.QueuedEmail) bool {
		return m.Number == invoice.Number && m.Late == -2
	})

	events := eventtest.New(c, eventtest.Only(catalog.Event{}, signals.Signal{}))
	c.Travel(10 * 24 * time.Hour) // 8 days late: the 7 day reminder, not the 1 day one too
	remind(1)
	c.AssertDatabaseHas("invoice_reminders", db.Values{"invoice_id": invoice.ID, "days": 7})
	c.AssertDatabaseMissing("invoice_reminders", db.Values{"invoice_id": invoice.ID, "days": 1})
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "invoicing.invoice_overdue" && e.Data["days_overdue"] == 8 })
	events.AssertDispatched(func(s signals.Signal) bool { return s.Key == "invoicing.invoice_overdue" })
}

func TestPaidInvoicesAndTurnedOffRemindersSendNothing(t *testing.T) {
	c := tests.New(t)
	mailtest.New(c)
	client := tests.Client(c)
	tests.ContactOf(c, client)
	paid := issue(t, c, client)
	if err := invoicing.MarkPaid(c.Context(), &paid); err != nil {
		t.Fatal(err)
	}
	issue(t, c, client)

	c.ActingAs(tests.Owner(c)).PutJSON("/settings/invoicing", map[string]any{"enabled": false, "before_due": []int{}, "after_due": []int{1}}).
		AssertRedirectContains("/")
	c.Travel(40 * 24 * time.Hour)
	if sent, err := invoicing.Remind(c.Context()); err != nil || sent != 0 {
		t.Errorf("sent %d reminders (%v), want none", sent, err)
	}
}

func TestStripeSendsRemindersButOverdueStillFires(t *testing.T) {
	c := tests.New(t, withStripe)
	fakeStripe(c, nil)
	mailtest.New(c)
	invoice := issue(t, c, tests.Client(c))
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))

	c.Travel(32 * 24 * time.Hour)
	if sent, err := invoicing.Remind(c.Context()); err != nil || sent != 0 {
		t.Errorf("sent %d reminders (%v), want Stripe to send them", sent, err)
	}
	c.AssertDatabaseHas("invoice_reminders", db.Values{"invoice_id": invoice.ID, "days": 1})
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "invoicing.invoice_overdue" })
}
