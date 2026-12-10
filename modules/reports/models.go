package reports

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

type Status string

const (
	// Draft reports wait for staff to look them over and send them.
	Draft Status = "draft"
	// Sent reports have gone to the client and show in their portal.
	Sent Status = "sent"
)

// Report is one client's monthly report: a note from staff and the sections modules added,
// frozen when it was generated so the client sees what staff reviewed.
type Report struct {
	ID       int64  `json:"id"`
	ClientID int64  `json:"client_id"`
	Month    string `json:"month"`
	Status   Status `json:"status" db:",default"`
	// Note is what staff write at the top, in Markdown.
	Note        *string           `json:"note"`
	Sections    db.JSON[[]Loaded] `json:"sections"`
	GeneratedAt time.Time         `json:"generated_at"`
	SentAt      *time.Time        `json:"sent_at"`
	SentBy      *int64            `json:"sent_by"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`

	Client *models.Client `json:"client,omitzero" model:"belongs_to"`
}

func (Report) TableName() string { return "client_reports" }

// Period is the month the report covers.
func (r Report) Period() Period {
	period, _ := PeriodOf(r.Month)

	return period
}

func createTables(ctx context.Context) error {
	return schema.Create(ctx, "client_reports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("month").Length(7)
		table.String("status").Length(8).Default(string(Draft))
		table.Text("note").Nullable()
		table.JSON("sections")
		table.Timestamp("generated_at")
		table.Timestamp("sent_at").Nullable()
		table.ForeignID("sent_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()
		table.Unique("client_id", "month")
	})
}
