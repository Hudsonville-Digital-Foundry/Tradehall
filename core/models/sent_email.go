package models

import (
	"time"

	"go.laravel.com/db"
)

// SentEmail is one email Tradehall sent, logged, or failed to send, kept so staff can see what
// went out. Write them through core/mailers.
type SentEmail struct {
	ID          int64                     `json:"id"`
	MessageID   string                    `json:"message_id"`
	Mailer      string                    `json:"mailer"`
	Status      string                    `json:"status"`
	Error       *string                   `json:"error"`
	Mailable    string                    `json:"mailable"`
	From        string                    `json:"from" db:"from_address"`
	To          string                    `json:"to" db:"to_addresses"`
	CC          string                    `json:"cc" db:"cc_addresses"`
	BCC         string                    `json:"bcc" db:"bcc_addresses"`
	ReplyTo     string                    `json:"reply_to" db:"reply_to"`
	Subject     string                    `json:"subject"`
	HTML        *string                   `json:"-"`
	Text        *string                   `json:"text"`
	Attachments db.JSON[[]SentAttachment] `json:"attachments"`
	Private     bool                      `json:"private"`
	CreatedAt   time.Time                 `json:"created_at"`
	UpdatedAt   time.Time                 `json:"updated_at"`
}

// SentAttachment names a file a sent email carried. The file itself isn't kept.
type SentAttachment struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
}
