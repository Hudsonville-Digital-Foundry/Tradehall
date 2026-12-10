package workspace

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/modules/reports"
)

func (*Workspace) ReportSections() []reports.Section {
	return []reports.Section{{Key: "workspace.licenses", Title: "Google Workspace", Order: 35, Load: licensesReport}}
}

// licensesReport is the client's licenses as they stand, seats in use, and, for accounts synced
// from Google, licensed people still without 2-Step Verification.
func licensesReport(ctx context.Context, clientID int64, _ reports.Period) (*reports.SectionData, error) {
	customers, err := model.Query[Customer]().With("subscriptions").WhereEq("client_id", clientID).WhereEq("portal_visible", true).OrderBy("name").Get(ctx)
	if err != nil || len(customers) == 0 {
		return nil, err
	}

	data := &reports.SectionData{}
	seats, unused, without, synced := 0, 0, 0, false
	for _, customer := range customers {
		for _, subscription := range customer.Subscriptions {
			seats += subscription.Seats
			row := reports.Row{Title: subscription.Product, Detail: fmt.Sprintf("%d seats", subscription.Seats)}
			if n, ok := subscription.Unused(); ok {
				unused += n
				row.Detail = fmt.Sprintf("%d of %d seats in use", *subscription.Assigned, subscription.Seats)
				if n > 0 {
					row.Badge, row.Tone = fmt.Sprintf("%d unused", n), reports.Warn
				}
			}
			if subscription.Plan == Annual && subscription.RenewsOn != nil {
				row.Detail += " · renews " + subscription.RenewsOn.Format("January 2, 2006")
			}
			if len(customers) > 1 {
				row.Detail = customer.Name + " · " + row.Detail
			}
			data.Rows = append(data.Rows, row)
		}
		if customer.SyncedAt == nil {
			continue
		}
		users, err := usersOf(ctx, customer)
		if err != nil {
			return nil, err
		}
		synced = true
		without += userSummary(users)["without_2sv"].(int)
	}
	if len(data.Rows) == 0 {
		return nil, nil
	}

	data.Stats = []reports.Stat{{Label: "Licenses", Value: fmt.Sprint(seats)}, {Label: "Unused", Value: fmt.Sprint(unused)}}
	if unused > 0 {
		data.Stats[1].Tone = reports.Warn
	}
	data.Summary = fmt.Sprintf("You have %d Google Workspace %s", seats, plural(seats, "license", "licenses"))
	if unused > 0 {
		data.Summary += fmt.Sprintf(", %d of them unused", unused)
	}
	data.Summary += "."
	if synced {
		stat := reports.Stat{Label: "Without 2-Step Verification", Value: fmt.Sprint(without), Tone: reports.Good}
		if without > 0 {
			stat.Tone = reports.Bad
			data.Summary += fmt.Sprintf(" %d licensed %s still %s 2-Step Verification set up.", without, plural(without, "person", "people"), plural(without, "doesn't have", "don't have"))
		}
		data.Stats = append(data.Stats, stat)
	}

	return data, nil
}
