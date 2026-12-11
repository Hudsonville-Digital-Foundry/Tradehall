// Package reports builds a monthly report for each client from sections other modules add, such
// as support tickets, website uptime, Microsoft 365 licenses, equipment, and hours worked. Reports
// are generated on the first of the month as drafts for staff to review, add a note to, and send;
// sent reports show in the client's portal.
package reports

import (
	"context"
	"fmt"
	"io/fs"

	"embed"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"tradehall/core"
	"tradehall/core/catalog"
	"tradehall/core/dashboard"
	"tradehall/core/models"
	"tradehall/core/tools"
)

const (
	// ViewPermission lets a person see client reports.
	ViewPermission = "reports.reports.view"
	// ManagePermission lets a person generate, edit, send, and remove client reports.
	ManagePermission = "reports.reports.manage"
	portalReports    = "reports.portal.reports"
)

//go:embed resources/views
var views embed.FS

type Reports struct {
	core.Defaults
}

func New() *Reports {
	return &Reports{}
}

func (*Reports) Register(app *laravel.Registrar) error {
	app.Migrations(db.Migration{Name: "2026_12_10_100000_create_client_reports", Run: createTables})
	files, err := fs.Sub(views, "resources/views")
	if err != nil {
		return err
	}
	app.Views("reports", files)
	app.Commands(&generateCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("reports:generate").MonthlyOn(1, "06:30").WithoutOverlapping()
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/reports", index)
			route.Post("/reports", store)
			route.Put("/reports/options", updateOptions)
			route.Get("/reports/{report}", show)
			route.Put("/reports/{report}", update)
			route.Delete("/reports/{report}", destroy)
			route.Post("/reports/{report}/sends", storeSend)
			route.Get("/clients/{client}/reports", clientTab)

			route.Get("/portal/reports", portalIndex)
			route.Get("/portal/reports/{report}", portalShow)
		})
	})

	return nil
}

func (*Reports) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "reports",
		Name:        "Client reports",
		Version:     "0.1.0",
		Description: "Monthly client reports built from every module's work, reviewed by staff and sent to the portal.",
	}
}

func (*Reports) Permissions() []core.Permission {
	return []core.Permission{
		{Key: ViewPermission, Label: "See monthly client reports", Resource: reportResource.Type},
		{Key: ManagePermission, Label: "Generate, edit, send, and remove monthly client reports", Resource: reportResource.Type},
	}
}

func (*Reports) PortalPermissions() []core.Permission {
	return []core.Permission{{Key: portalReports, Label: "Read their monthly reports", Resource: reportResource.Type}}
}

func (*Reports) Navigation() []core.NavItem {
	return []core.NavItem{{Label: "Reports", Href: "/reports", Group: core.NavWork, Icon: "chart-column", Order: 48, Permission: ViewPermission}}
}

func (*Reports) PortalNavigation() []core.NavItem {
	return []core.NavItem{{Label: "Reports", Href: "/portal/reports", Icon: "chart-column", Order: 30, Permission: portalReports, Check: portalHasReports}}
}

func (*Reports) ClientTabs() []core.ClientTab {
	return []core.ClientTab{{Label: "Reports", Path: "/clients/{client}/reports", Group: core.ClientWork, Order: 30, Permission: ViewPermission, Summary: reportSummary, Optional: true}}
}

func (*Reports) Dashboard() []dashboard.Source {
	return []dashboard.Source{{Order: 41, Permission: ManagePermission, Load: loadDashboard}}
}

func (*Reports) Events() []catalog.Kind {
	report := map[string]any{"id": 5, "client_id": 7, "month": "2026-11", "status": "draft", "sent_at": nil, "path": "/reports/5", "portal_path": "/portal/reports/5"}

	return []catalog.Kind{
		{Key: "reports.report_ready", Module: "reports", Label: "Client report ready", Description: "A client's monthly report was generated and waits for review.", Example: map[string]any{"report": report}},
		{Key: "reports.report_sent", Module: "reports", Label: "Client report sent", Description: "A client's monthly report was emailed to them and opened in their portal.", Example: map[string]any{"report": report}},
	}
}

func (*Reports) Tools() []tools.Tool {
	return allTools()
}

func (*Reports) Tour() []core.TourStep {
	return []core.TourStep{{
		Key:   "reports.reports",
		Title: "Client reports",
		Body:  "On the first of each month Tradehall drafts a report for every client from the work you did: tickets, website uptime, Microsoft 365, equipment, and hours. Add a note, look it over, and send it.",
		Try:   "Generate last month's report for a client.",
		Href:  "/reports",
	}}
}

func (*Reports) PortalTour() []core.TourStep {
	return []core.TourStep{{
		Key:   "reports.reports",
		Title: "Reports",
		Body:  "A monthly summary of the work we did for you.",
		Href:  "/portal/reports",
	}}
}

func portalHasReports(ctx context.Context, user *models.User) (bool, int, error) {
	visible, err := visibleReports(ctx, user, portalReports)
	if err != nil {
		return false, 0, err
	}
	exists, err := model.Query[Report]().Scope(visible).WhereEq("status", string(Sent)).Exists(ctx)

	return exists, 0, err
}

type generateCommand struct{}

func (*generateCommand) Name() string { return "reports:generate" }
func (*generateCommand) Description() string {
	return "Generate last month's report for every client that had something to report"
}

func (*generateCommand) Run(ctx context.Context, out *console.Console) error {
	period := LastMonth(ctx)
	options, err := LoadOptions(ctx)
	if err != nil {
		return err
	}
	clients, err := model.Query[models.Client]().OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	result, err := GenerateAll(ctx, period, clients, options.AutoSend)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("%s: %d generated, %d sent, %d with nothing to report, %d failed to send.", period.Label(), result.Created, result.Sent, result.Empty, result.Failed))

	return nil
}

// loadDashboard lists drafts waiting to be reviewed and sent.
func loadDashboard(ctx context.Context, user *models.User) ([]dashboard.Widget, error) {
	visible, err := visibleReports(ctx, user, ManagePermission)
	if err != nil {
		return nil, err
	}
	drafts, err := model.Query[Report]().Scope(visible).With("client").WhereEq("status", string(Draft)).OrderBy("month").Limit(6).Get(ctx)
	if err != nil || len(drafts) == 0 {
		return nil, err
	}
	items := make([]dashboard.Item, len(drafts))
	for i, report := range drafts {
		items[i] = dashboard.NewItem(report.Client.Name, report.Period().Label(), reportPath(report)).WithBadge("Review", dashboard.Attention)
	}

	return []dashboard.Widget{dashboard.NewList("Client reports to send", "", items).WithHref("/reports?status=draft")}, nil
}
