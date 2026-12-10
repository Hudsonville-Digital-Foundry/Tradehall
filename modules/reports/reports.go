package reports

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/core/settings"
)

var (
	// ErrAlreadySent is returned when regenerating or changing a report the client already has.
	ErrAlreadySent = errors.New("this report was already sent, so it can't change")
	// ErrNothingToReport is returned when no module has anything for the client's month.
	ErrNothingToReport = errors.New("nothing happened for this client that month, so there's nothing to report")
	// ErrNoRecipients is returned when a client has nobody to email.
	ErrNoRecipients = errors.New("the client has no portal contacts, primary contact, or email address to send to")
)

const optionsKey = "reports.options"

// Options are how monthly reports run.
type Options struct {
	// AutoSend emails each report as soon as it's generated, skipping review.
	AutoSend bool `json:"auto_send"`
	// Skip lists the keys of sections no report includes, such as "timesheets.hours".
	Skip []string `json:"skip"`
}

func LoadOptions(ctx context.Context) (Options, error) {
	options, _, err := settings.Get[Options](ctx, optionsKey)
	if options.Skip == nil {
		options.Skip = []string{}
	}

	return options, err
}

func SaveOptions(ctx context.Context, options Options) error {
	return settings.Put(ctx, optionsKey, options)
}

func find(ctx context.Context, id any) (Report, error) {
	return model.Query[Report]().With("client").Find(ctx, id)
}

// Generate builds the client's report for the month from every module's sections, or rebuilds a
// draft, keeping its note.
func Generate(ctx context.Context, clientID int64, period Period, by *models.User) (Report, error) {
	options, err := LoadOptions(ctx)
	if err != nil {
		return Report{}, err
	}
	sections := load(ctx, clientID, period, options.Skip)
	if len(sections) == 0 {
		return Report{}, ErrNothingToReport
	}
	now := date.Now(ctx)
	existing, err := model.Query[Report]().WhereEq("client_id", clientID).WhereEq("month", period.Month).First(ctx)
	switch {
	case err == nil && existing.Status == Sent:
		return existing, ErrAlreadySent
	case err == nil:
		if _, err := db.Table("client_reports").WhereEq("id", existing.ID).Update(ctx, db.Values{
			"sections": db.NewJSON(sections), "generated_at": now, "updated_at": now,
		}); err != nil {
			return existing, err
		}
		return find(ctx, existing.ID)
	case !db.IsNotFound(err):
		return Report{}, err
	}

	id, err := db.Table("client_reports").InsertGetID(ctx, db.Values{
		"client_id": clientID, "month": period.Month, "status": string(Draft), "sections": db.NewJSON(sections),
		"generated_at": now, "created_at": now, "updated_at": now,
	})
	if err != nil {
		return Report{}, err
	}
	report, err := find(ctx, id)
	if err != nil {
		return report, err
	}
	if err := record(ctx, report, by, "Generated the "+period.Label()+" report."); err != nil {
		return report, err
	}

	return report, catalog.Publish(ctx, "reports.report_ready", &clientID, map[string]any{"report": payload(report)})
}

// Generated counts what GenerateAll did.
type Generated struct {
	Created int `json:"created"`
	Sent    int `json:"sent"`
	Empty   int `json:"empty"`
	Failed  int `json:"failed"`
}

// GenerateAll makes the month's report for each of the clients that doesn't have one yet and had
// something to report. With send on, each new report goes straight to the client.
func GenerateAll(ctx context.Context, period Period, clients []models.Client, send bool) (Generated, error) {
	var result Generated
	have, err := model.Query[Report]().WhereEq("month", period.Month).Get(ctx)
	if err != nil {
		return result, err
	}
	done := map[int64]bool{}
	for _, report := range have {
		done[report.ClientID] = true
	}
	for _, client := range clients {
		if done[client.ID] {
			continue
		}
		report, err := Generate(ctx, client.ID, period, nil)
		if errors.Is(err, ErrNothingToReport) {
			result.Empty++
			continue
		}
		if err != nil {
			return result, err
		}
		result.Created++
		if send {
			if _, err := Send(ctx, report, nil); err != nil {
				result.Failed++
				continue
			}
			result.Sent++
		}
	}

	return result, nil
}

// SetNote saves what staff write at the top of a draft.
func SetNote(ctx context.Context, report Report, note *string) (Report, error) {
	if report.Status == Sent {
		return report, ErrAlreadySent
	}
	if note != nil && strings.TrimSpace(*note) == "" {
		note = nil
	}
	if _, err := db.Table("client_reports").WhereEq("id", report.ID).Update(ctx, db.Values{"note": note, "updated_at": date.Now(ctx)}); err != nil {
		return report, err
	}

	return find(ctx, report.ID)
}

// Send emails the report to the client and opens it in their portal.
func Send(ctx context.Context, report Report, by *models.User) (Report, error) {
	if report.Status == Sent {
		return report, ErrAlreadySent
	}
	recipients, err := models.Recipients(ctx, report.ClientID)
	if err != nil {
		return report, err
	}
	if len(recipients) == 0 {
		return report, ErrNoRecipients
	}
	now := date.Now(ctx)
	values := db.Values{"status": string(Sent), "sent_at": now, "updated_at": now}
	if by != nil {
		values["sent_by"] = by.ID
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("client_reports").WhereEq("id", report.ID).Update(ctx, values); err != nil {
			return err
		}
		if report, err = find(ctx, report.ID); err != nil {
			return err
		}
		message := ReportMail{Report: report, Label: report.Period().Label(), URL: urls.To(ctx, portalPath(report))}
		for _, loaded := range report.Sections.V {
			if loaded.Data != nil && loaded.Data.Summary != "" {
				message.Highlights = append(message.Highlights, loaded.Data.Summary)
			}
		}
		if err := lmail.To(recipients...).Queue(ctx, message); err != nil {
			return err
		}
		if err := record(ctx, report, by, "Sent the "+report.Period().Label()+" report to the client."); err != nil {
			return err
		}

		return catalog.Publish(ctx, "reports.report_sent", &report.ClientID, map[string]any{"report": payload(report)})
	})

	return report, err
}

// Remove deletes a report, sent or not.
func Remove(ctx context.Context, report Report) error {
	return model.Delete(ctx, &report)
}

// ReportMail tells a client their monthly report is ready.
type ReportMail struct {
	Report     Report
	Label      string
	Highlights []string
	URL        string
}

func (m ReportMail) Build() lmail.Message {
	subject := "Your " + m.Label + " report"
	if m.Report.Client != nil {
		subject += " for " + m.Report.Client.Name
	}

	return lmail.Message{Subject: subject, View: "reports::mail.report", Data: m}
}

func record(ctx context.Context, report Report, by *models.User, description string) error {
	entry := activity.Entry{ClientID: report.ClientID, Module: "reports", Description: description, URL: reportPath(report)}
	if by != nil {
		entry.UserID = &by.ID
	}
	_, err := activity.Record(ctx, entry)

	return err
}

func payload(r Report) map[string]any {
	return map[string]any{
		"id": r.ID, "client_id": r.ClientID, "month": r.Month, "status": r.Status, "sent_at": r.SentAt,
		"path": reportPath(r), "portal_path": portalPath(r),
	}
}

func reportPath(r Report) string { return fmt.Sprintf("/reports/%d", r.ID) }
func portalPath(r Report) string { return fmt.Sprintf("/portal/reports/%d", r.ID) }
