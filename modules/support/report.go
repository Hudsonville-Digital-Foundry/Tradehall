package support

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/modules/reports"
)

func (*Support) ReportSections() []reports.Section {
	return []reports.Section{{Key: "support.tickets", Title: "Support", Order: 10, Load: ticketsReport}}
}

// ticketsReport is the month's support requests: how many came in, how many were resolved, and
// which. A ticket counts as resolved in the month it was last closed.
func ticketsReport(ctx context.Context, clientID int64, period reports.Period) (*reports.SectionData, error) {
	start, end := period.Start(ctx), period.End(ctx)
	opened, err := model.Query[Ticket]().WhereEq("client_id", clientID).WhereGe("created_at", start).WhereLt("created_at", end).Count(ctx)
	if err != nil {
		return nil, err
	}
	resolved, err := model.Query[Ticket]().WhereEq("client_id", clientID).WhereEq("status", string(StatusClosed)).
		WhereGe("updated_at", start).WhereLt("updated_at", end).OrderBy("updated_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	open, err := model.Query[Ticket]().WhereEq("client_id", clientID).WhereNe("status", string(StatusClosed)).WhereLt("created_at", end).Count(ctx)
	if err != nil {
		return nil, err
	}
	if opened == 0 && len(resolved) == 0 && open == 0 {
		return nil, nil
	}

	data := &reports.SectionData{
		Summary: fmt.Sprintf("%d support %s came in and %d %s resolved.", opened, pick(opened, "request", "requests"), len(resolved), pick(len(resolved), "was", "were")),
		Stats: []reports.Stat{
			{Label: "New requests", Value: fmt.Sprint(opened)},
			{Label: "Resolved", Value: fmt.Sprint(len(resolved)), Tone: reports.Good},
			{Label: "Still open", Value: fmt.Sprint(open)},
		},
	}
	for i, ticket := range resolved {
		if i == 10 {
			data.Rows = append(data.Rows, reports.Row{Title: fmt.Sprintf("and %d more", len(resolved)-10)})
			break
		}
		data.Rows = append(data.Rows, reports.Row{Title: ticket.Subject, Detail: "Resolved " + ticket.UpdatedAt.In(start.Location()).Format("January 2"), Badge: "Resolved", Tone: reports.Good})
	}

	return data, nil
}

func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}
