package mailers

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/settings"
)

// Tags that tie an email to the record it's about, and to the one message, so SendGrid's events
// for it can be found again. SendGrid hands custom args back on every event.
const (
	recordTag   = "th_record"
	recordIDTag = "th_record_id"
	messageTag  = "th_message"
)

const trackingKey = "mail.tracking"

// Track tags message as being about a record, such as an invoice, so the record's page can show
// when the email went out, whether it arrived, and, with tracking on, when it was opened and
// clicked. kind names the record (invoice, quote, proposal, contract, ticket_reply).
func Track(message mail.Message, kind string, id int64) mail.Message {
	tags := maps.Clone(message.Tags)
	if tags == nil {
		tags = map[string]string{}
	}
	tags[recordTag] = kind
	tags[recordIDTag] = strconv.FormatInt(id, 10)
	message.Tags = tags

	return message
}

// TrackingSettings says whether Tradehall asks SendGrid to track opens and clicks on emails about
// invoices, quotes, proposals, contracts, and ticket replies. Both start off.
type TrackingSettings struct {
	Opens  bool `json:"opens"`
	Clicks bool `json:"clicks"`
}

// Tracking is the settings with whether they can work.
type Tracking struct {
	TrackingSettings
	// Available is true when email goes through SendGrid (its API, or SMTP to smtp.sendgrid.net)
	// and its delivery events reach Tradehall. Otherwise Reason says what's missing.
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
	// Events is true when SendGrid's delivery events reach Tradehall, so record pages can say
	// whether an email arrived even without open tracking.
	Events bool `json:"events"`
}

// On reports whether opens or clicks are being tracked now.
func (t Tracking) On() bool {
	return t.Available && (t.Opens || t.Clicks)
}

// CurrentTracking returns the tracking settings and whether they can work with how email is sent.
func CurrentTracking(ctx context.Context) (Tracking, error) {
	saved, _, err := settings.Get[TrackingSettings](ctx, trackingKey)
	if err != nil {
		return Tracking{}, err
	}
	current, err := Current(ctx)
	if err != nil {
		return Tracking{}, err
	}
	events, err := CurrentEvents(ctx)
	if err != nil {
		return Tracking{}, err
	}

	t := Tracking{TrackingSettings: saved, Events: events.PublicKey != ""}
	switch {
	case Held(ctx):
		t.Reason = "Email is held in the demo, so nothing is tracked."
	case !sendsThroughSendGrid(current):
		t.Reason = "Open and click tracking needs SendGrid: connect it under Settings > Integrations, or send over SMTP through smtp.sendgrid.net."
	case !t.Events:
		t.Reason = "Turn on SendGrid's delivery events first, so opens and clicks reach Tradehall."
	default:
		t.Available = true
	}

	return t, nil
}

// SaveTracking saves the tracking settings. With a webhook Settings > Integrations set up, it
// also makes sure SendGrid posts opens and clicks to it; warning says when that didn't work, or
// when someone has to tick them in SendGrid themselves.
func SaveTracking(ctx context.Context, s TrackingSettings) (warning string, err error) {
	if err := settings.Put(ctx, trackingKey, s); err != nil {
		return "", err
	}
	if !s.Opens && !s.Clicks {
		return "", nil
	}
	current, err := Current(ctx)
	if err != nil {
		return "", err
	}
	events, err := CurrentEvents(ctx)
	if err != nil {
		return "", err
	}
	if events.WebhookID == "" || current.SendGridKey == "" {
		return "In SendGrid's Event Webhook settings, make sure Opened and Clicked are ticked.", nil
	}
	if err := sendGridCall(ctx, current.SendGridKey, http.MethodPatch,
		"/v3/user/webhooks/event/settings/"+url.PathEscape(events.WebhookID), eventWebhookSettings(events.URL), nil); err != nil {
		return "SendGrid's event webhook couldn't be set to send opens and clicks: " + err.Error(), nil
	}

	return "", nil
}

func sendsThroughSendGrid(s Settings) bool {
	switch s.Mailer {
	case SendGrid:
		return true
	case SMTP:
		return sendGridHost(s.SMTP.Host)
	}

	return false
}

func sendGridHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	return host == "sendgrid.net" || strings.HasSuffix(host, ".sendgrid.net")
}

// TrackedEmail is one email about a record, to one recipient, and what SendGrid said became of it.
type TrackedEmail struct {
	ID         int64  `json:"id"`
	RecordType string `json:"record_type"`
	RecordID   int64  `json:"record_id"`
	MessageID  string `json:"-"`
	Recipient  string `json:"recipient"`
	Subject    string `json:"subject"`
	// Tracked is true when opens or clicks were being tracked when the email went out.
	Tracked bool      `json:"tracked"`
	SentAt  time.Time `json:"sent_at"`
	// Status is sent until SendGrid reports: delivered, deferred, bounced, blocked, or dropped.
	Status       string     `json:"status"`
	StatusDetail *string    `json:"status_detail"`
	StatusAt     *time.Time `json:"status_at"`
	OpenedAt     *time.Time `json:"opened_at"`
	LastOpenedAt *time.Time `json:"last_opened_at"`
	Opens        int        `json:"opens"`
	// MachineOpens counts opens SendGrid flagged as made by a machine, mostly Apple Mail Privacy
	// Protection loading every email's images whether or not anyone reads it.
	MachineOpens  int        `json:"machine_opens"`
	ClickedAt     *time.Time `json:"clicked_at"`
	LastClickedAt *time.Time `json:"last_clicked_at"`
	Clicks        int        `json:"clicks"`
	LastURL       *string    `json:"last_url"`
	CreatedAt     time.Time  `json:"-"`
	UpdatedAt     time.Time  `json:"-"`
}

func (TrackedEmail) TableName() string { return "email_tracking" }

// MigrateTracking creates the table, for core's migrations.
func MigrateTracking(ctx context.Context) error {
	return schema.Create(ctx, "email_tracking", func(table *schema.Blueprint) {
		table.ID()
		table.String("record_type")
		table.BigInteger("record_id")
		table.String("message_id")
		table.String("recipient")
		table.Text("subject")
		table.Boolean("tracked").Default(false)
		table.Timestamp("sent_at")
		table.String("status")
		table.Text("status_detail").Nullable()
		table.Timestamp("status_at").Nullable()
		table.Timestamp("opened_at").Nullable()
		table.Timestamp("last_opened_at").Nullable()
		table.Integer("opens").Default(0)
		table.Integer("machine_opens").Default(0)
		table.Timestamp("clicked_at").Nullable()
		table.Timestamp("last_clicked_at").Nullable()
		table.Integer("clicks").Default(0)
		table.Text("last_url").Nullable()
		table.Timestamps()

		table.Unique("message_id", "recipient")
		table.Index("record_type", "record_id")
	})
}

// EmailsFor returns the emails about records of one kind, newest first, keyed by record ID.
func EmailsFor(ctx context.Context, kind string, ids ...int64) (map[int64][]TrackedEmail, error) {
	found := map[int64][]TrackedEmail{}
	if len(ids) == 0 {
		return found, nil
	}
	rows, err := model.Query[TrackedEmail]().WhereEq("record_type", kind).WhereIn("record_id", ids).
		OrderByDesc("sent_at").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		found[row.RecordID] = append(found[row.RecordID], row)
	}

	return found, nil
}

// Activity is what a record's page shows about its emails.
type Activity struct {
	Tracking Tracking       `json:"tracking"`
	Emails   []TrackedEmail `json:"emails"`
}

// ActivityFor returns the emails about one record, with the tracking settings.
func ActivityFor(ctx context.Context, kind string, id int64) (Activity, error) {
	tracking, err := CurrentTracking(ctx)
	if err != nil {
		return Activity{}, err
	}
	emails, err := EmailsFor(ctx, kind, id)
	if err != nil {
		return Activity{}, err
	}

	return Activity{Tracking: tracking, Emails: orEmpty(emails[id])}, nil
}

func orEmpty(emails []TrackedEmail) []TrackedEmail {
	if emails == nil {
		return []TrackedEmail{}
	}

	return emails
}

// plan is what deliver does for an email about a record.
type plan struct {
	opens, clicks bool
	tags          map[string]string
}

type planKey struct{}

func planFrom(ctx context.Context) *plan {
	p, _ := ctx.Value(planKey{}).(*plan)
	return p
}

// prepare decides whether email is about a record and is tracked, tags it with its message ID,
// and tells the transport. Sign-in emails get click tracking turned off, so SendGrid never
// rewrites their links, whatever the SendGrid account's own setting.
func prepare(ctx context.Context, transport mail.Transport, email *mail.Email) (context.Context, bool) {
	private := slices.Contains(privateMailables, email.MailableName)
	_, about := email.Tags[recordTag]
	if !about && !private {
		return ctx, false
	}

	p := &plan{}
	if about && !services(ctx).hold && sendGridTransport(transport) {
		if tracking, err := CurrentTracking(ctx); err == nil && tracking.On() {
			p.opens, p.clicks = tracking.Opens, tracking.Clicks
		}
	}
	if about {
		email.Tags = maps.Clone(email.Tags)
		email.Tags[messageTag] = email.ID
		p.tags = email.Tags
	}
	if smtp, ok := transport.(*SMTPTransport); ok && sendGridHost(smtp.Settings.Host) {
		email.Headers = maps.Clone(email.Headers)
		if email.Headers == nil {
			email.Headers = map[string]string{}
		}
		email.Headers["X-SMTPAPI"] = smtpAPI(p)
	}

	return context.WithValue(ctx, planKey{}, p), about
}

func sendGridTransport(transport mail.Transport) bool {
	switch t := transport.(type) {
	case *SendGridTransport:
		return true
	case *SMTPTransport:
		return sendGridHost(t.Settings.Host)
	}

	return false
}

// smtpAPI is SendGrid's X-SMTPAPI header, which carries custom args and tracking over SMTP.
func smtpAPI(p *plan) string {
	enable := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	header := map[string]any{
		"filters": map[string]any{
			"opentrack":  map[string]any{"settings": map[string]any{"enable": enable(p.opens)}},
			"clicktrack": map[string]any{"settings": map[string]any{"enable": enable(p.clicks), "enable_text": 0}},
		},
	}
	if len(p.tags) > 0 {
		header["unique_args"] = p.tags
	}
	data, _ := json.Marshal(header)

	return string(data)
}

type sendGridTracking struct {
	ClickTracking sendGridClickTracking `json:"click_tracking"`
	OpenTracking  sendGridOpenTracking  `json:"open_tracking"`
}

type sendGridClickTracking struct {
	Enable     bool `json:"enable"`
	EnableText bool `json:"enable_text"`
}

type sendGridOpenTracking struct {
	Enable bool `json:"enable"`
}

func (p *plan) sendGrid() *sendGridTracking {
	return &sendGridTracking{
		ClickTracking: sendGridClickTracking{Enable: p.clicks},
		OpenTracking:  sendGridOpenTracking{Enable: p.opens},
	}
}

// recordTracked keeps a row per recipient of an email about a record, once it has gone out.
func recordTracked(ctx context.Context, email *mail.Email) error {
	p := planFrom(ctx)
	id, err := strconv.ParseInt(email.Tags[recordIDTag], 10, 64)
	if err != nil {
		return nil
	}
	now := date.Now(ctx)
	rows := []db.Values{}
	for _, to := range slices.Concat(email.To, email.CC) {
		rows = append(rows, db.Values{
			"record_type": email.Tags[recordTag],
			"record_id":   id,
			"message_id":  email.ID,
			"recipient":   strings.ToLower(to.Email),
			"subject":     email.Subject,
			"tracked":     p != nil && (p.opens || p.clicks),
			"sent_at":     now,
			"status":      Sent,
			"created_at":  now,
			"updated_at":  now,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	_, err = db.Table("email_tracking").Upsert(ctx, rows, []string{"message_id", "recipient"}, []string{"updated_at"})

	return err
}

// trackEvent applies one of SendGrid's events to the email it's about, when the email is one
// Tradehall follows.
func trackEvent(ctx context.Context, e sendGridEvent) error {
	if e.Message == "" || e.Email == "" {
		return nil
	}
	row, err := model.Query[TrackedEmail]().WhereEq("message_id", e.Message).
		WhereEq("recipient", strings.ToLower(strings.TrimSpace(e.Email))).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	at := time.Unix(e.Timestamp, 0).UTC()
	values := db.Values{}

	switch e.Event {
	case "open":
		values["opens"] = db.Raw("opens + 1")
		if e.MachineOpen {
			values["machine_opens"] = db.Raw("machine_opens + 1")
		}
		if row.OpenedAt == nil || at.Before(*row.OpenedAt) {
			values["opened_at"] = at
		}
		if row.LastOpenedAt == nil || at.After(*row.LastOpenedAt) {
			values["last_opened_at"] = at
		}
		// An open proves it arrived, even if the delivered event is late.
		if row.Status == Sent {
			values["status"], values["status_at"] = "delivered", at
		}
	case "click":
		values["clicks"] = db.Raw("clicks + 1")
		if row.ClickedAt == nil || at.Before(*row.ClickedAt) {
			values["clicked_at"] = at
		}
		if row.LastClickedAt == nil || at.After(*row.LastClickedAt) {
			values["last_clicked_at"] = at
			if e.URL != "" {
				values["last_url"] = e.URL
			}
		}
	case "delivered", "deferred", "bounce", "dropped":
		if row.StatusAt != nil && at.Before(*row.StatusAt) {
			return nil
		}
		status, detail := e.Event, e.Reason
		switch {
		case e.Event == "bounce" && e.Type == "blocked":
			status = "blocked"
		case e.Event == "bounce":
			status = "bounced"
		case e.Event == "deferred":
			detail = e.Response
		}
		// A late deferral doesn't undo a delivery.
		if status == "deferred" && row.Status == "delivered" {
			return nil
		}
		values["status"], values["status_at"], values["status_detail"] = status, at, nullable(detail)
	default:
		return nil
	}
	values["updated_at"] = date.Now(ctx)
	_, err = db.Table("email_tracking").WhereEq("id", row.ID).Update(ctx, values)

	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}

	return s
}
