package mailers

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
)

// SendGridTransport sends email through SendGrid's v3 Mail Send API, for hosts that block
// outgoing SMTP ports. Where SMTP works, SendGrid's SMTP relay does the same job.
type SendGridTransport struct {
	// Key is a SendGrid API key with the Mail Send permission (SENDGRID_API_KEY).
	Key string
	// Endpoint overrides https://api.sendgrid.com, such as for SendGrid's EU region
	// (https://api.eu.sendgrid.com).
	Endpoint string
}

func (t *SendGridTransport) endpoint() string {
	return strings.TrimRight(cmp.Or(t.Endpoint, "https://api.sendgrid.com"), "/")
}

func (t *SendGridTransport) Send(ctx context.Context, email *mail.Email) error {
	if t.Key == "" {
		return errors.New("sendgrid: there's no API key: set SENDGRID_API_KEY, or the key in Settings > Email")
	}
	payload, err := sendGridPayload(ctx, email)
	if err != nil {
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	res, err := httpclient.Token(t.Key).
		Timeout(30*time.Second).
		Body(data, "application/json").
		Post(ctx, t.endpoint()+"/v3/mail/send")
	if err != nil {
		return fmt.Errorf("sendgrid: couldn't send the email: %w", err)
	}
	if !res.Successful() {
		return rejected(res.Status, sendGridMessage(res.Body, res.Text()))
	}

	return nil
}

// Check makes sure the key works and may send email.
func (t *SendGridTransport) Check(ctx context.Context) error {
	if t.Key == "" {
		return errors.New("sendgrid: enter an API key")
	}
	res, err := httpclient.Token(t.Key).Timeout(15*time.Second).Get(ctx, t.endpoint()+"/v3/scopes")
	if err != nil {
		return fmt.Errorf("sendgrid: couldn't reach SendGrid: %w", err)
	}
	if res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden {
		return errors.New("sendgrid: SendGrid didn't accept the API key")
	}
	if !res.Successful() {
		return fmt.Errorf("sendgrid: SendGrid answered HTTP %d: %s", res.Status, sendGridMessage(res.Body, res.Text()))
	}

	var scopes struct {
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(res.Body, &scopes); err != nil {
		return fmt.Errorf("sendgrid: couldn't read SendGrid's answer: %w", err)
	}
	if !slices.Contains(scopes.Scopes, "mail.send") {
		return errors.New("sendgrid: the API key can't send email: give it the Mail Send permission")
	}

	return nil
}

func sendGridMessage(body []byte, text string) string {
	var answer struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &answer) == nil && len(answer.Errors) > 0 {
		messages := make([]string, len(answer.Errors))
		for i, e := range answer.Errors {
			messages[i] = e.Message
		}
		return strings.Join(messages, "; ")
	}

	return strings.TrimSpace(text)
}

func rejected(status int, message string) error {
	return &rejection{&mail.RejectedError{
		Provider: "SendGrid",
		Status:   status,
		Err:      fmt.Errorf("sendgrid: SendGrid rejected the email with HTTP %d: %s", status, message),
	}}
}

// rejection is a SendGrid refusal. A 4xx other than 429 means the email or key is wrong, which
// retrying won't change.
type rejection struct{ *mail.RejectedError }

func (r *rejection) Unwrap() error { return r.RejectedError }

func (r *rejection) Permanent() bool {
	return r.Status >= 400 && r.Status < 500 && r.Status != http.StatusTooManyRequests
}

type sendGridAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type sendGridContent struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type sendGridAttachment struct {
	Content     string `json:"content"`
	Filename    string `json:"filename"`
	Type        string `json:"type,omitempty"`
	Disposition string `json:"disposition"`
	ContentID   string `json:"content_id,omitempty"`
}

type sendGridPersonalization struct {
	To  []sendGridAddress `json:"to"`
	CC  []sendGridAddress `json:"cc,omitempty"`
	BCC []sendGridAddress `json:"bcc,omitempty"`
}

type sendGridMail struct {
	Personalizations []sendGridPersonalization `json:"personalizations"`
	From             sendGridAddress           `json:"from"`
	ReplyToList      []sendGridAddress         `json:"reply_to_list,omitempty"`
	Subject          string                    `json:"subject"`
	Content          []sendGridContent         `json:"content"`
	Attachments      []sendGridAttachment      `json:"attachments,omitempty"`
	Headers          map[string]string         `json:"headers,omitempty"`
	CustomArgs       map[string]string         `json:"custom_args,omitempty"`
	TrackingSettings *sendGridTracking         `json:"tracking_settings,omitempty"`
}

func sendGridAddresses(list []mail.Address) []sendGridAddress {
	if len(list) == 0 {
		return nil
	}
	out := make([]sendGridAddress, len(list))
	for i, a := range list {
		out[i] = sendGridAddress{Email: a.Email, Name: a.Name}
	}

	return out
}

func sendGridPayload(ctx context.Context, email *mail.Email) (*sendGridMail, error) {
	p := &sendGridMail{
		Personalizations: []sendGridPersonalization{{
			To:  sendGridAddresses(email.To),
			CC:  sendGridAddresses(email.CC),
			BCC: sendGridAddresses(email.BCC),
		}},
		From:        sendGridAddress{Email: email.From.Email, Name: email.From.Name},
		ReplyToList: sendGridAddresses(email.ReplyTo),
		Subject:     email.Subject,
		Headers:     email.Headers,
		CustomArgs:  email.Tags,
	}
	if plan := planFrom(ctx); plan != nil {
		p.TrackingSettings = plan.sendGrid()
	}
	// SendGrid wants plain text before HTML, and no empty parts.
	if email.Text != "" {
		p.Content = append(p.Content, sendGridContent{"text/plain", email.Text})
	}
	if email.HTML != "" {
		p.Content = append(p.Content, sendGridContent{"text/html", email.HTML})
	}
	if len(p.Content) == 0 {
		p.Content = []sendGridContent{{"text/plain", " "}}
	}

	remaining := int64(mail.AttachmentLimit)
	for _, file := range email.Attachments {
		data, err := file.Read(ctx)
		if err != nil {
			return nil, err
		}
		if remaining -= int64(len(data)); remaining < 0 {
			return nil, fmt.Errorf("sendgrid: the attachment %s takes the email's attachments over %d MiB", file.Name(), mail.AttachmentLimit>>20)
		}
		disposition := "attachment"
		if file.ContentID() != "" && email.HTML != "" {
			disposition = "inline"
		}
		p.Attachments = append(p.Attachments, sendGridAttachment{
			Content:     base64.StdEncoding.EncodeToString(data),
			Filename:    file.Name(),
			Type:        sendGridType(file.ContentType()),
			Disposition: disposition,
			ContentID:   file.ContentID(),
		})
	}
	return p, nil
}

// sendGridType drops a content type's parameters, because SendGrid refuses an attachment type
// containing ';' or line breaks (such as "text/calendar; charset=utf-8").
func sendGridType(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType == "" {
		return "application/octet-stream"
	}
	return mediaType
}
