package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/models"
	"tradehall/mails"
	"tradehall/tests"
)

func sentEmails(t *testing.T, c *laraveltest.Client) []models.SentEmail {
	t.Helper()
	emails, err := model.Query[models.SentEmail]().OrderBy("id").Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return emails
}

func TestSentEmailKeepsEveryEmailAndPreviewsIt(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	err := mail.To(mail.Addr("ada@example.com")).CC(mail.Addr("bob@example.com")).Send(c.Context(), mail.Message{
		Subject: "Invoice INV-00001",
		HTML:    `<p>Your invoice is ready.</p><script>alert(1)</script>`,
		Attachments: []mail.Attachment{
			mail.AttachData([]byte("%PDF-1.4"), "INV-00001.pdf"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	emails := sentEmails(t, c)
	if len(emails) != 1 {
		t.Fatalf("kept %d emails, want 1", len(emails))
	}
	email := emails[0]
	if email.Status != mailers.Logged || email.Mailer != mailers.Log || email.To != "ada@example.com" ||
		email.CC != "bob@example.com" || email.HTML == nil || email.Private {
		t.Errorf("kept %+v", email)
	}
	if len(email.Attachments.V) != 1 || email.Attachments.V[0].Name != "INV-00001.pdf" {
		t.Errorf("attachments %+v", email.Attachments.V)
	}

	c.ActingAs(owner).Get("/settings/sent-email").AssertOK().AssertInertia("Settings/SentEmail/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("emails.data", 1)
			props.Equals("emails.data.0.subject", "Invoice INV-00001")
			props.Equals("held", false)
		})
	c.ActingAs(owner).Get("/settings/sent-email?search=nobody").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("emails.data", 0) })
	c.ActingAs(owner).Get("/settings/sent-email?search=BOB&status=logged").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("emails.data", 1) })

	show := fmt.Sprintf("/settings/sent-email/%d", email.ID)
	c.ActingAs(owner).Get(show).AssertOK().AssertInertia("Settings/SentEmail/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("has_html", true)
			props.Equals("email.to", "ada@example.com")
			props.Missing("email.html")
		})
	// The email's own HTML runs in a sandbox with no scripts, framed only by this app.
	c.ActingAs(owner).Get(show+"/html").AssertOK().
		AssertSee("Your invoice is ready.").
		AssertHeaderContains("Content-Security-Policy", "sandbox").
		AssertHeaderContains("Content-Security-Policy", "default-src 'none'").
		AssertHeaderContains("Content-Security-Policy", "frame-ancestors 'self'")

	clerk := tests.StaffWith(c, "clients.view")
	c.ActingAs(clerk).Get("/settings/sent-email").AssertForbidden()
	c.ActingAs(clerk).Get(show).AssertForbidden()
	c.ActingAs(clerk).Get(show + "/html").AssertForbidden()
	c.ActingAs(tests.StaffWith(c, access.Email)).Get(show).AssertOK()
}

func TestSentEmailKeepsFailuresAndARetryUpdatesTheSameEmail(t *testing.T) {
	c := tests.New(t)
	sendgrid := httpclienttest.New(c).Respond("api.sendgrid.com/v3/mail/send", httpclienttest.NewSequence(
		httpclienttest.Status(500),
		httpclienttest.Status(202),
	))
	s := mailers.Settings{Mailer: mailers.SendGrid, SendGridKey: "SG.key"}
	email := testEmail(t)

	if err := s.Send(c.Context(), email); err == nil {
		t.Fatal("the first send succeeded, want SendGrid's 500")
	}
	if kept := sentEmails(t, c); len(kept) != 1 || kept[0].Status != mailers.Failed || kept[0].Error == nil {
		t.Fatalf("after the failure: %+v", kept)
	}

	if err := s.Send(c.Context(), email); err != nil {
		t.Fatal(err)
	}
	kept := sentEmails(t, c)
	if len(kept) != 1 || kept[0].Status != mailers.Sent || kept[0].Error != nil || kept[0].Mailer != mailers.SendGrid {
		t.Fatalf("after the retry: %+v", kept)
	}
	if kept[0].BCC != "audit@example.com" {
		t.Errorf("bcc %q", kept[0].BCC)
	}
	sendgrid.AssertSentCount(2)
}

func TestSentEmailKeepsNoSignInLinks(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	err := mail.To(mail.Addr("new@example.com")).Send(c.Context(), mails.Invitation{
		Name: "New", Business: "Acme", InvitedBy: "Owner", URL: "https://example.com/invitations/secret-token",
	})
	if err != nil {
		t.Fatal(err)
	}

	kept := sentEmails(t, c)
	if len(kept) != 1 || !kept[0].Private || kept[0].HTML != nil || kept[0].Text != nil {
		t.Fatalf("kept %+v", kept)
	}
	if !strings.HasPrefix(kept[0].Subject, "You're invited") {
		t.Errorf("subject %q", kept[0].Subject)
	}
	show := fmt.Sprintf("/settings/sent-email/%d", kept[0].ID)
	c.ActingAs(owner).Get(show).AssertOK().AssertDontSee("secret-token")
	c.ActingAs(owner).Get(show + "/html").AssertNotFound()
}

func TestTheDemoHoldsEveryEmail(t *testing.T) {
	c := tests.New(t, withDemo())
	outbound := httpclienttest.New(c).PreventStrayRequests()
	owner := tests.Owner(c)

	// Even settings that name SendGrid only log in a demo.
	held := mailers.Settings{Mailer: mailers.SendGrid, SendGridKey: "SG.key", FromAddress: "hello@acme.test"}
	if err := mailers.Save(c.Context(), held); err != nil {
		t.Fatal(err)
	}
	if err := mail.To(mail.Addr("ada@example.com")).Send(c.Context(), mail.Message{Subject: "Hi", Text: "Hello"}); err != nil {
		t.Fatal(err)
	}
	if err := held.Send(c.Context(), testEmail(t)); err != nil {
		t.Fatal(err)
	}
	outbound.AssertNothingSent()

	kept := sentEmails(t, c)
	if len(kept) != 2 {
		t.Fatalf("kept %d emails, want 2", len(kept))
	}
	for _, email := range kept {
		if email.Status != mailers.Logged || email.Mailer != mailers.Log {
			t.Errorf("kept %+v, want it logged", email)
		}
	}

	c.ActingAs(owner).Get("/settings/sent-email").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("held", true)
			props.Count("emails.data", 2)
		})
}

func TestOldSentEmailIsPruned(t *testing.T) {
	c := tests.New(t)
	for _, age := range []int{mailers.KeepDays + 1, 1} {
		at := date.Now(c.Context()).AddDate(0, 0, -age)
		err := model.Create(c.Context(), &models.SentEmail{
			MessageID: fmt.Sprintf("msg-%d", age), Mailer: mailers.Log, Status: mailers.Logged, Subject: "Hi",
			Attachments: db.NewJSON([]models.SentAttachment{}), CreatedAt: at, UpdatedAt: at,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	c.Command("mail:prune-sent").AssertSuccessful()

	kept := sentEmails(t, c)
	if len(kept) != 1 || kept[0].MessageID != "msg-1" || time.Since(kept[0].CreatedAt) > 48*time.Hour {
		t.Fatalf("kept %+v", kept)
	}
}
