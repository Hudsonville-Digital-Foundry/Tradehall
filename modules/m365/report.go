package m365

import (
	"context"
	"fmt"

	"go.laravel.com/model"

	"tradehall/modules/reports"
)

func (*M365) ReportSections() []reports.Section {
	return []reports.Section{{Key: "m365.licenses", Title: "Microsoft 365", Order: 30, Load: licensesReport}}
}

// licensesReport is the client's licenses as they stand, seats in use, and, for tenants synced
// from Microsoft, licensed people still without MFA.
func licensesReport(ctx context.Context, clientID int64, _ reports.Period) (*reports.SectionData, error) {
	tenants, err := model.Query[Tenant]().With("subscriptions").WhereEq("client_id", clientID).WhereEq("portal_visible", true).OrderBy("name").Get(ctx)
	if err != nil || len(tenants) == 0 {
		return nil, err
	}

	data := &reports.SectionData{}
	seats, unused, withoutMFA, known := 0, 0, 0, false
	for _, tenant := range tenants {
		for _, subscription := range tenant.Subscriptions {
			seats += subscription.Seats
			row := reports.Row{Title: subscription.Product, Detail: fmt.Sprintf("%d seats", subscription.Seats)}
			if n, ok := subscription.Unused(); ok {
				unused += n
				row.Detail = fmt.Sprintf("%d of %d seats in use", *subscription.Assigned, subscription.Seats)
				if n > 0 {
					row.Badge, row.Tone = fmt.Sprintf("%d unused", n), reports.Warn
				}
			}
			if subscription.Term != Monthly && subscription.RenewsOn != nil {
				row.Detail += " · renews " + subscription.RenewsOn.Format("January 2, 2006")
			}
			if len(tenants) > 1 {
				row.Detail = tenant.Name + " · " + row.Detail
			}
			data.Rows = append(data.Rows, row)
		}
		users, err := usersOf(ctx, tenant)
		if err != nil {
			return nil, err
		}
		summary := userSummary(users)
		withoutMFA += summary["without_mfa"].(int)
		known = known || summary["mfa_known"].(bool)
	}
	if len(data.Rows) == 0 {
		return nil, nil
	}

	data.Stats = []reports.Stat{{Label: "Licenses", Value: fmt.Sprint(seats)}, {Label: "Unused", Value: fmt.Sprint(unused)}}
	if unused > 0 {
		data.Stats[1].Tone = reports.Warn
	}
	data.Summary = fmt.Sprintf("You have %d Microsoft 365 %s", seats, plural(seats, "license", "licenses"))
	if unused > 0 {
		data.Summary += fmt.Sprintf(", %d of them unused", unused)
	}
	data.Summary += "."
	if known {
		mfa := reports.Stat{Label: "Without MFA", Value: fmt.Sprint(withoutMFA), Tone: reports.Good}
		if withoutMFA > 0 {
			mfa.Tone = reports.Bad
			data.Summary += fmt.Sprintf(" %d licensed %s still %s multi-factor sign-in set up.", withoutMFA, plural(withoutMFA, "person", "people"), plural(withoutMFA, "doesn't have", "don't have"))
		}
		data.Stats = append(data.Stats, mfa)
	}

	return data, nil
}
