package websites

import (
	"context"
	"time"

	"go.laravel.com/schema"

	"tradehall/core/models"
)

// Status is what the last checks found.
type Status string

const (
	// Unknown is a website not checked yet.
	Unknown Status = "unknown"
	Up      Status = "up"
	// Down is a website that failed two checks in a row.
	Down Status = "down"
	// Paused is a website whose checks are off.
	Paused Status = "paused"
)

// Website is a site a business builds or looks after for a client: where it lives, what it's
// built with, and what the uptime and certificate checks last found.
type Website struct {
	ID            int64   `json:"id"`
	ClientID      int64   `json:"client_id"`
	Name          string  `json:"name"`
	URL           string  `json:"url" db:"url"`
	Host          *string `json:"host"`
	Stack         *string `json:"stack"`
	RepositoryURL *string `json:"repository_url" db:"repository_url"`
	AdminURL      *string `json:"admin_url" db:"admin_url"`
	ExpectedText  *string `json:"expected_text"`
	Notes         *string `json:"notes"`
	Monitored     bool    `json:"monitored" db:",default"`
	PortalVisible bool    `json:"portal_visible" db:",default"`

	Status         Status     `json:"status" db:",default"`
	Failures       int        `json:"failures" db:",default"`
	LastCheckedAt  *time.Time `json:"last_checked_at"`
	LastStatusCode *int       `json:"last_status_code"`
	LastResponseMs *int       `json:"last_response_ms"`
	LastError      *string    `json:"last_error"`
	DownSince      *time.Time `json:"down_since"`

	CertExpiresAt *time.Time `json:"cert_expires_at"`
	CertIssuer    *string    `json:"cert_issuer"`
	CertError     *string    `json:"cert_error"`
	// CertReminder is the smallest reminder threshold, in days, already sent for CertExpiresAt.
	CertReminder *int `json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

// Outage is a stretch of time a website was down, open until a check finds it up again.
type Outage struct {
	ID        int64      `json:"id"`
	WebsiteID int64      `json:"website_id"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
	Reason    string     `json:"reason"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (Outage) TableName() string { return "website_outages" }

// CertDaysLeft is the whole days until the certificate expires, negative once it has.
func (w Website) CertDaysLeft(now time.Time) (int, bool) {
	if w.CertExpiresAt == nil {
		return 0, false
	}

	return int(w.CertExpiresAt.Sub(now).Hours() / 24), true
}

// Uptime is the share of the window, from 0 to 100, the website was up, counting only time since
// it was added. ok is false when there's no time to measure yet.
func Uptime(website Website, outages []Outage, since, now time.Time) (float64, bool) {
	if website.CreatedAt.After(since) {
		since = website.CreatedAt
	}
	window := now.Sub(since)
	if window <= 0 {
		return 0, false
	}
	var down time.Duration
	for _, outage := range outages {
		start, end := outage.StartedAt, now
		if outage.EndedAt != nil {
			end = *outage.EndedAt
		}
		if start.Before(since) {
			start = since
		}
		if end.After(start) {
			down += end.Sub(start)
		}
	}
	if down > window {
		down = window
	}

	return 100 * float64(window-down) / float64(window), true
}

func createWebsitesTables(ctx context.Context) error {
	err := schema.Create(ctx, "websites", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("url").Length(2048)
		table.String("host").Nullable()
		table.String("stack").Nullable()
		table.String("repository_url").Length(2048).Nullable()
		table.String("admin_url").Length(2048).Nullable()
		table.String("expected_text").Nullable()
		table.Text("notes").Nullable()
		table.Boolean("monitored").Default(true)
		table.Boolean("portal_visible").Default(true)
		table.String("status").Length(16).Default(string(Unknown))
		table.Integer("failures").Default(0)
		table.Timestamp("last_checked_at").Nullable()
		table.Integer("last_status_code").Nullable()
		table.Integer("last_response_ms").Nullable()
		table.Text("last_error").Nullable()
		table.Timestamp("down_since").Nullable()
		table.Timestamp("cert_expires_at").Nullable()
		table.String("cert_issuer").Nullable()
		table.Text("cert_error").Nullable()
		table.Integer("cert_reminder").Nullable()
		table.Timestamps()

		table.Index("status")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "website_outages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("website_id").Constrained().CascadeOnDelete()
		table.Timestamp("started_at")
		table.Timestamp("ended_at").Nullable()
		table.Text("reason")
		table.Timestamps()

		table.Index("website_id", "started_at")
	})
}
