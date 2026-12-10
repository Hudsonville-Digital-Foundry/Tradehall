package mailers

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// What became of a sent email.
const (
	Sent   = "sent"
	Logged = "logged"
	Failed = "failed"
)

// KeepDays is how long Sent email keeps an email.
const KeepDays = 30

// privateMailables carry a link or code that signs someone in. Sent email keeps their subject and
// recipients but not their bodies, so nobody who can read the list can use the link.
var privateMailables = []string{
	"auth.ResetPasswordEmail",
	"auth.VerificationEmail",
	"mails.Invitation",
}

// recorded is a mailer whose emails Sent email keeps.
type recorded struct {
	name      string
	transport mail.Transport
}

func (t recorded) Send(ctx context.Context, email *mail.Email) error {
	return deliver(ctx, t.name, t.transport, email)
}

// deliver sends email through transport and keeps a copy for Sent email. When delivery is held, as
// in the demo, it logs the email instead, so nothing leaves the server.
func deliver(ctx context.Context, mailer string, transport mail.Transport, email *mail.Email) error {
	if services(ctx).hold {
		mailer, transport = Log, mail.LogTransport{}
	}

	ctx, about := prepare(ctx, transport, email)
	err := transport.Send(ctx, email)
	status := Sent
	switch {
	case err != nil:
		status = Failed
	case mailer == Log:
		status = Logged
	}

	if recordErr := record(ctx, mailer, status, email, err); recordErr != nil {
		slog.ErrorContext(ctx, "mailers: couldn't keep a copy of an email for Sent email", "id", email.ID, "error", recordErr)
	}
	if about && err == nil {
		if trackErr := recordTracked(ctx, email); trackErr != nil {
			slog.ErrorContext(ctx, "mailers: couldn't note an email on its record", "id", email.ID, "error", trackErr)
		}
	}

	return err
}

// record keeps one row per email: a queued email that fails and is retried updates its row.
func record(ctx context.Context, mailer, status string, email *mail.Email, failure error) error {
	private := slices.Contains(privateMailables, email.MailableName)
	var html, text *string
	if !private {
		if email.HTML != "" {
			html = &email.HTML
		}
		if email.Text != "" {
			text = &email.Text
		}
	}
	var problem *string
	if failure != nil {
		message := failure.Error()
		problem = &message
	}
	attachments := []models.SentAttachment{}
	for _, attachment := range email.Attachments {
		if attachment.ContentID() == "" {
			attachments = append(attachments, models.SentAttachment{Name: attachment.Name(), ContentType: attachment.ContentType()})
		}
	}

	now := date.Now(ctx)
	_, err := db.Table("sent_emails").Upsert(ctx, []db.Values{{
		"message_id":    email.ID,
		"mailer":        mailer,
		"status":        status,
		"error":         problem,
		"mailable":      email.MailableName,
		"from_address":  email.From.String(),
		"to_addresses":  addresses(email.To),
		"cc_addresses":  addresses(email.CC),
		"bcc_addresses": addresses(email.BCC),
		"reply_to":      addresses(email.ReplyTo),
		"subject":       email.Subject,
		"html":          html,
		"text":          text,
		"attachments":   db.NewJSON(attachments),
		"private":       private,
		"created_at":    now,
		"updated_at":    now,
	}}, []string{"message_id"}, []string{"mailer", "status", "error", "updated_at"})

	return err
}

func addresses(list []mail.Address) string {
	parts := make([]string, len(list))
	for i, address := range list {
		parts[i] = address.String()
	}

	return strings.Join(parts, ", ")
}

// Held reports whether email is logged instead of delivered, as in the demo.
func Held(ctx context.Context) bool {
	return services(ctx).hold
}

// pruneCommand deletes kept emails older than KeepDays.
type pruneCommand struct{}

func (*pruneCommand) Name() string { return "mail:prune-sent" }
func (*pruneCommand) Description() string {
	return fmt.Sprintf("Delete emails in Sent email older than %d days", KeepDays)
}

func (*pruneCommand) Run(ctx context.Context, out *console.Console) error {
	before := date.Now(ctx).AddDate(0, 0, -KeepDays)
	deleted, err := model.Query[models.SentEmail]().Where("created_at", "<", before).Delete(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Deleted %d emails.", deleted))

	return nil
}
