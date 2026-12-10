package websites

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"tradehall/modules/reports"
)

func (*Websites) ReportSections() []reports.Section {
	return []reports.Section{{Key: "websites.uptime", Title: "Websites", Order: 20, Load: uptimeReport}}
}

// uptimeReport is each monitored website's uptime over the month and how often it went down.
func uptimeReport(ctx context.Context, clientID int64, period reports.Period) (*reports.SectionData, error) {
	start, end := period.Start(ctx), period.End(ctx)
	if now := date.Now(ctx); now.Before(end) {
		end = now
	}
	found, err := model.Query[Website]().WhereEq("client_id", clientID).WhereEq("monitored", true).
		WhereEq("portal_visible", true).WhereLt("created_at", end).OrderBy("name").Get(ctx)
	if err != nil || len(found) == 0 {
		return nil, err
	}

	data := &reports.SectionData{}
	lowest, outages := 100.0, 0
	for _, website := range found {
		down, err := model.Query[Outage]().WhereEq("website_id", website.ID).WhereLt("started_at", end).
			WhereGroup(func(q *model.Builder[Outage]) *model.Builder[Outage] {
				return q.WhereNull("ended_at").OrWhereGt("ended_at", start)
			}).Get(ctx)
		if err != nil {
			return nil, err
		}
		uptime, ok := Uptime(website, down, start, end)
		if !ok {
			continue
		}
		lowest, outages = min(lowest, uptime), outages+len(down)
		row := reports.Row{Title: website.Name, Detail: website.URL, Badge: fmt.Sprintf("%s up", percent(uptime)), Tone: reports.Good}
		if len(down) > 0 {
			row.Detail += fmt.Sprintf(" · down %d %s", len(down), times(len(down)))
		}
		if uptime < 99 {
			row.Tone = reports.Warn
		}
		data.Rows = append(data.Rows, row)
	}
	if len(data.Rows) == 0 {
		return nil, nil
	}

	data.Stats = []reports.Stat{
		{Label: "Websites watched", Value: fmt.Sprint(len(data.Rows))},
		{Label: "Lowest uptime", Value: percent(lowest), Tone: reports.Good},
		{Label: "Outages", Value: fmt.Sprint(outages)},
	}
	if lowest < 99 {
		data.Stats[1].Tone = reports.Warn
	}
	data.Summary = fmt.Sprintf("We checked your %s every five minutes; %s up at least %s of the month.",
		pickWord(len(data.Rows), "website", "websites"), pickWord(len(data.Rows), "it was", "each was"), percent(lowest))

	return data, nil
}

func percent(p float64) string {
	if p >= 99.995 {
		return "100%"
	}

	return fmt.Sprintf("%.2f%%", p)
}

func times(n int) string {
	if n == 1 {
		return "time"
	}

	return "times"
}

func pickWord(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
