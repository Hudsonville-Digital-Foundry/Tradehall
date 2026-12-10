package timesheets

import (
	"context"
	"fmt"

	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/modules/reports"
)

func (*Timesheets) ReportSections() []reports.Section {
	return []reports.Section{{Key: "timesheets.hours", Title: "Hours", Order: 50, Load: hoursReport}}
}

// hoursReport is the time logged for the client in the month and what it went to.
func hoursReport(ctx context.Context, clientID int64, period reports.Period) (*reports.SectionData, error) {
	entries, err := model.Query[TimeEntry]().WhereEq("client_id", clientID).WhereGe("worked_on", period.From).
		WhereLe("worked_on", period.To).OrderBy("worked_on").OrderBy("id").Get(ctx)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	total := numeric.FromInt(0)
	for _, entry := range entries {
		total = total.Add(entry.Hours)
	}
	hours := total.Round(2).String()

	data := &reports.SectionData{
		Summary: fmt.Sprintf("We spent %s hours on your work.", hours),
		Stats:   []reports.Stat{{Label: "Hours", Value: hours}, {Label: "Entries", Value: fmt.Sprint(len(entries))}},
	}
	for i, entry := range entries {
		if i == 15 {
			data.Rows = append(data.Rows, reports.Row{Title: fmt.Sprintf("and %d more", len(entries)-15)})
			break
		}
		data.Rows = append(data.Rows, reports.Row{Title: entry.Description, Detail: entry.WorkedOn.Format("January 2"), Badge: entry.Hours.Round(2).String() + " h"})
	}

	return data, nil
}
