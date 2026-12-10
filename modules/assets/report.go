package assets

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/model"

	"tradehall/modules/reports"
)

func (*Assets) ReportSections() []reports.Section {
	return []reports.Section{{Key: "assets.equipment", Title: "Equipment", Order: 40, Load: equipmentReport}}
}

// warrantyWindow is how many days past the month the report looks for warranties ending.
const warrantyWindow = 90

// equipmentReport is how much equipment is under care now, what was added in the month, and the
// warranties ending in the months after it.
func equipmentReport(ctx context.Context, clientID int64, period reports.Period) (*reports.SectionData, error) {
	base := func() *model.Builder[Asset] {
		return model.Query[Asset]().WhereEq("client_id", clientID).WhereEq("portal_visible", true).WhereNe("status", string(Retired))
	}
	total, err := base().Count(ctx)
	if err != nil || total == 0 {
		return nil, err
	}
	added, err := base().WhereGe("created_at", period.Start(ctx)).WhereLt("created_at", period.End(ctx)).Count(ctx)
	if err != nil {
		return nil, err
	}
	ending, err := base().WhereNotNull("warranty_ends_on").WhereGt("warranty_ends_on", period.To).
		WhereLe("warranty_ends_on", period.To.AddDays(warrantyWindow)).OrderBy("warranty_ends_on").Limit(10).Get(ctx)
	if err != nil {
		return nil, err
	}

	data := &reports.SectionData{
		Summary: fmt.Sprintf("We look after %d %s for you.", total, plural(total, "device", "devices")),
		Stats: []reports.Stat{
			{Label: "Devices", Value: fmt.Sprint(total)},
			{Label: "Added this month", Value: fmt.Sprint(added)},
			{Label: "Warranties ending soon", Value: fmt.Sprint(len(ending))},
		},
	}
	if len(ending) > 0 {
		data.Stats[2].Tone = reports.Warn
		data.Summary += fmt.Sprintf(" %d %s in the next three months.", len(ending), plural(len(ending), "warranty ends", "warranties end"))
	}
	for _, asset := range ending {
		detail := makeModel(asset)
		if asset.AssignedTo != nil {
			detail = joinDetail(detail, *asset.AssignedTo)
		}
		data.Rows = append(data.Rows, reports.Row{
			Title: asset.Name, Detail: detail, Badge: "Warranty ends " + asset.WarrantyEndsOn.Format("Jan 2, 2006"), Tone: reports.Warn,
		})
	}

	return data, nil
}

func makeModel(a Asset) string {
	out := ""
	for _, part := range []*string{a.Manufacturer, a.Model} {
		if part != nil {
			out = strings.TrimSpace(out + " " + *part)
		}
	}

	return out
}

func joinDetail(a, b string) string {
	if a == "" {
		return b
	}

	return a + " · " + b
}
