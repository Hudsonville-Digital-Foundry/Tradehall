package feature_test

import (
	"crypto/tls"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"tradehall/core/access"
	"tradehall/core/mailers"
	"tradehall/core/settings"
	"tradehall/tests"
)

func testEmail(t *testing.T) *mail.Email {
	t.Helper()
	email, err := mailers.TestEmail(mailers.Settings{FromAddress: "hello@example.com", FromName: "Acme"}, mail.Address{Email: "ada@example.com"}, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	email.BCC = []mail.Address{{Email: "audit@example.com"}}

	return email
}

func TestSMTPSendsOverSTARTTLSAndSignsIn(t *testing.T) {
	c := tests.New(t)
	server := newSMTPServer(t, func(s *smtpServer) { s.startTLS = true })

	transport := &mailers.SMTPTransport{
		Settings:  mailers.SMTPSettings{Host: "127.0.0.1", Port: server.port(), Username: "apikey", Password: "secret", Encryption: mailers.StartTLS},
		TLSConfig: &tls.Config{RootCAs: server.roots()},
	}
	if err := transport.Send(c.Context(), testEmail(t)); err != nil {
		t.Fatal(err)
	}

	got := server.snapshot()
	if !got.secured || len(got.logins) != 1 || got.logins[0] != "apikey" {
		t.Errorf("secured %v, logins %v; want a STARTTLS connection signed in as apikey", got.secured, got.logins)
	}
	if got.from != "hello@example.com" || strings.Join(got.rcpts, ",") != "ada@example.com,audit@example.com" {
		t.Errorf("envelope from %q to %v", got.from, got.rcpts)
	}
	if !strings.Contains(got.data, "Subject: Test email from Acme") || strings.Contains(got.data, "audit@example.com") {
		t.Errorf("message should have its subject and hide the Bcc:\n%s", got.data)
	}
}

func TestSMTPSendsOverImplicitTLS(t *testing.T) {
	c := tests.New(t)
	server := newSMTPServer(t, func(s *smtpServer) { s.implicitTLS = true })

	transport := &mailers.SMTPTransport{
		Settings:  mailers.SMTPSettings{Host: "127.0.0.1", Port: server.port(), Username: "u", Password: "secret", Encryption: mailers.TLS},
		TLSConfig: &tls.Config{RootCAs: server.roots()},
	}
	if err := transport.Send(c.Context(), testEmail(t)); err != nil {
		t.Fatal(err)
	}
	if got := server.snapshot(); !got.secured || got.messages != 1 {
		t.Errorf("secured %v, messages %d", got.secured, got.messages)
	}
}

func TestSMTPRequiresSTARTTLSWhenAskedTo(t *testing.T) {
	c := tests.New(t)
	server := newSMTPServer(t, nil)

	transport := &mailers.SMTPTransport{Settings: mailers.SMTPSettings{Host: "127.0.0.1", Port: server.port(), Encryption: mailers.StartTLS}}
	err := transport.Send(c.Context(), testEmail(t))
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("err = %v, want a refusal to send without STARTTLS", err)
	}
	if server.snapshot().messages != 0 {
		t.Error("sent the email in plain text")
	}
}

func TestSMTPRefusalsArePermanentAndWrongPasswordsSay(t *testing.T) {
	c := tests.New(t)
	server := newSMTPServer(t, func(s *smtpServer) { s.reject = "ada@example.com" })

	transport := &mailers.SMTPTransport{Settings: mailers.SMTPSettings{Host: "127.0.0.1", Port: server.port(), Encryption: mailers.None}}
	err := transport.Send(c.Context(), testEmail(t))
	var permanent interface{ Permanent() bool }
	if !errors.As(err, &permanent) || !permanent.Permanent() {
		t.Errorf("err = %v, want a permanent refusal", err)
	}

	transport.Settings.Username, transport.Settings.Password = "u", "wrong"
	if err := transport.Check(c.Context()); err == nil || !strings.Contains(err.Error(), "username and password") {
		t.Errorf("err = %v, want a bad login", err)
	}
}

func TestEmailSettingsNeedTheirPermission(t *testing.T) {
	c := tests.New(t)

	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/settings/email").AssertForbidden()
	c.ActingAs(tests.StaffWith(c, access.Email)).Get("/settings/email").AssertOK().AssertInertia("Settings/Email")
}

func smtpForm(server *smtpServer, password string) map[string]any {
	return map[string]any{
		"mailer": "smtp", "host": "127.0.0.1", "port": server.port(), "username": "apikey", "password": password,
		"encryption": "none", "from_address": "hello@acme.test", "from_name": "Acme",
	}
}

func TestSavedSMTPSettingsSendTheAppsEmail(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	server := newSMTPServer(t, nil)

	c.ActingAs(owner).PutJSON("/settings/email", smtpForm(server, "wrong")).AssertInvalid("mailer")
	if current, _ := mailers.Current(c.Context()); current.Mailer != mailers.Log {
		t.Fatalf("saved settings that can't sign in: %+v", current)
	}

	c.ActingAs(owner).PutJSON("/settings/email", smtpForm(server, "secret")).AssertRedirect("/settings/email")

	raw, _, _ := settings.Get[map[string]any](c.Context(), "mail.delivery")
	if encoded, _ := json.Marshal(raw); strings.Contains(string(encoded), "secret") {
		t.Errorf("the password is stored in the clear: %s", encoded)
	}

	// An empty password keeps the saved one.
	c.ActingAs(owner).PutJSON("/settings/email", smtpForm(server, "")).AssertRedirect("/settings/email")
	current, err := mailers.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if current.Mailer != mailers.SMTP || current.SMTP.Password != "secret" || !current.HasPassword {
		t.Fatalf("settings %+v", current)
	}

	// Email the app sends without naming a sender goes through the saved server, from the saved
	// address.
	if err := mail.To(mail.Addr("ada@example.com")).Send(c.Context(), mail.Message{Subject: "Hi", Text: "Hello"}); err != nil {
		t.Fatal(err)
	}
	got := server.snapshot()
	if got.from != "hello@acme.test" || !strings.Contains(got.data, `From: "Acme" <hello@acme.test>`) {
		t.Errorf("from %q, message:\n%s", got.from, got.data)
	}
}

func TestTheTestButtonSendsWithUnsavedSettings(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	server := newSMTPServer(t, nil)

	c.ActingAs(owner).PostJSON("/settings/email/test", smtpForm(server, "secret")).AssertRedirect("/")
	got := server.snapshot()
	if got.messages != 1 || len(got.rcpts) != 1 || got.rcpts[0] != owner.Email {
		t.Errorf("messages %d to %v, want one to %s", got.messages, got.rcpts, owner.Email)
	}
	if current, _ := mailers.Current(c.Context()); current.Mailer != mailers.Log {
		t.Errorf("the test saved the settings: %+v", current)
	}

	c.ActingAs(owner).PostJSON("/settings/email/test", smtpForm(server, "wrong")).AssertInvalid("test")
}

func TestTheEnvironmentsMailerWins(t *testing.T) {
	server := newSMTPServer(t, nil)
	c := tests.New(t, laraveltest.Env(map[string]string{
		"MAIL_MAILER":          "smtp",
		"MAIL_SMTP_HOST":       "127.0.0.1",
		"MAIL_SMTP_PORT":       portString(server),
		"MAIL_SMTP_USERNAME":   "apikey",
		"MAIL_SMTP_PASSWORD":   "secret",
		"MAIL_SMTP_ENCRYPTION": "none",
		"MAIL_FROM_ADDRESS":    "hello@env.test",
	}))
	owner := tests.Owner(c)

	current, err := mailers.Current(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !current.FromEnv || current.Mailer != mailers.SMTP || current.SMTP.Password != "" || !current.HasPassword {
		t.Errorf("settings %+v, want the environment's SMTP server without its password", current)
	}

	c.ActingAs(owner).PutJSON("/settings/email", map[string]any{"mailer": "log", "from_address": "x@y.test"}).AssertInvalid("mailer")

	c.ActingAs(owner).PostJSON("/settings/email/test", map[string]any{}).AssertRedirect("/")
	if got := server.snapshot(); got.messages != 1 || got.from != "hello@env.test" {
		t.Errorf("messages %d from %q", got.messages, got.from)
	}
}

func TestSendGridAPISendsAndChecksTheKey(t *testing.T) {
	c := tests.New(t)
	sendgrid := httpclienttest.New(c).
		Respond("api.sendgrid.com/v3/mail/send", httpclienttest.Status(202)).
		Respond("api.sendgrid.com/v3/scopes", httpclienttest.JSON(map[string]any{"scopes": []string{"alerts.read"}}))

	transport := &mailers.SendGridTransport{Key: "SG.key"}
	if err := transport.Send(c.Context(), testEmail(t)); err != nil {
		t.Fatal(err)
	}
	sendgrid.AssertSent(func(req *httpclienttest.Request) bool {
		var body struct {
			Personalizations []struct {
				To []struct {
					Email string `json:"email"`
				} `json:"to"`
				BCC []struct {
					Email string `json:"email"`
				} `json:"bcc"`
			} `json:"personalizations"`
			From struct {
				Email string `json:"email"`
			} `json:"from"`
			Content []struct {
				Type string `json:"type"`
			} `json:"content"`
		}
		if json.Unmarshal(req.Body, &body) != nil || len(body.Personalizations) != 1 {
			return false
		}
		p := body.Personalizations[0]
		return req.Header.Get("Authorization") == "Bearer SG.key" && body.From.Email == "hello@example.com" &&
			p.To[0].Email == "ada@example.com" && p.BCC[0].Email == "audit@example.com" && body.Content[0].Type == "text/plain"
	})

	if err := transport.Check(c.Context()); err == nil || !strings.Contains(err.Error(), "Mail Send") {
		t.Errorf("err = %v, want a key without the Mail Send permission", err)
	}
}

func TestSendGridAttachmentTypesLeaveOutParameters(t *testing.T) {
	c := tests.New(t)
	sendgrid := httpclienttest.New(c).Respond("api.sendgrid.com/v3/mail/send", httpclienttest.Status(202))

	email := testEmail(t)
	email.Attachments = []mail.Attachment{
		mail.AttachData([]byte("BEGIN:VCALENDAR"), "invite.ics").WithMime("text/calendar; charset=utf-8"),
		mail.AttachData([]byte("notes"), "notes.txt").WithMime("text/plain;\r\n charset=utf-8"),
		mail.AttachData([]byte("?"), "blob").WithMime("not a type;"),
	}
	if err := (&mailers.SendGridTransport{Key: "SG.key"}).Send(c.Context(), email); err != nil {
		t.Fatal(err)
	}
	sendgrid.AssertSent(func(req *httpclienttest.Request) bool {
		var body struct {
			Attachments []struct {
				Type string `json:"type"`
			} `json:"attachments"`
		}
		if json.Unmarshal(req.Body, &body) != nil || len(body.Attachments) != 3 {
			return false
		}
		want := []string{"text/calendar", "text/plain", "application/octet-stream"}
		for i, a := range body.Attachments {
			if a.Type != want[i] {
				t.Errorf("attachment %d type %q, want %q", i, a.Type, want[i])
			}
		}
		return true
	})
}
