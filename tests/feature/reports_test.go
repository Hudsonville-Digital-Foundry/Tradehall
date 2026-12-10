package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/reports"
	"tradehall/modules/support"
	"tradehall/modules/timesheets"
	"tradehall/tests"
)

// busyMonth gives the client a ticket, a website with an outage, hours, equipment, and licenses in
// last month.
func busyMonth(t *testing.T, c *laraveltest.Client, owner *models.User, client *models.Client) reports.Period {
	t.Helper()
	ctx := c.Context()
	period := reports.LastMonth(ctx)
	inMonth := period.Start(ctx).Add(5 * 24 * time.Hour)

	contact := tests.ContactOf(c, client)
	ticket, err := support.OpenTicket(ctx, client.ID, contact, "Printer offline", "It won't print.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("tickets").WhereEq("id", ticket.ID).Update(ctx, db.Values{
		"status": string(support.StatusClosed), "created_at": inMonth, "updated_at": inMonth.Add(2 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	website := addWebsite(t, c, owner, client, map[string]any{"name": "Shop site"})
	if _, err := db.Table("websites").WhereEq("id", website.ID).Update(ctx, db.Values{"created_at": period.Start(ctx).Add(-24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("website_outages").Insert(ctx, db.Values{
		"website_id": website.ID, "started_at": inMonth, "ended_at": inMonth.Add(time.Hour), "reason": "Timed out",
		"created_at": inMonth, "updated_at": inMonth,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := timesheets.Log(ctx, owner, client.ID, period.From.AddDays(3), numeric.MustParse("1.5"), "Patched the server"); err != nil {
		t.Fatal(err)
	}
	addAsset(t, c, owner, client, map[string]any{"warranty_ends_on": period.To.AddDays(30).String()})
	tenant := addTenant(t, c, owner, client, nil)
	c.ActingAs(owner).PostJSON("/m365/"+itoa(tenant.ID)+"/subscriptions", map[string]any{
		"product": "Business Premium", "seats": 5, "assigned": 4, "term": "monthly", "bills_as": "none",
	}).AssertRedirect("/m365/" + itoa(tenant.ID))

	return period
}

func TestAMonthlyReportGathersEveryModuleAndIsSentAfterReview(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	period := busyMonth(t, c, owner, client)
	contact, err := model.Query[models.User]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).PostJSON("/reports", map[string]any{"client_id": client.ID, "month": period.Month}).AssertRedirectContains("/reports/")
	report, err := model.Query[reports.Report]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, section := range report.Sections.V {
		keys = append(keys, section.Key)
	}
	if got := strings.Join(keys, " "); got != "support.tickets websites.uptime m365.licenses assets.equipment timesheets.hours" {
		t.Fatalf("the report has sections %s", got)
	}
	show := tests.Page(c.ActingAs(owner).Get("/reports/"+itoa(report.ID)), "Reports/Show")
	for _, want := range []string{"Printer offline", "99.", "Business Premium", "1 unused", "Patched the server", "Warranty ends"} {
		if !strings.Contains(show.Body, want) {
			t.Errorf("the review page lacks %q", want)
		}
	}

	c.ActingAs(&contact).Get("/portal/reports/" + itoa(report.ID)).AssertNotFound()
	c.ActingAs(owner).PutJSON("/reports/"+itoa(report.ID), map[string]any{"note": "A quiet month. **Next:** replace the old switch."}).
		AssertRedirect("/reports/" + itoa(report.ID))
	c.ActingAs(owner).PostJSON("/reports", map[string]any{"client_id": client.ID, "month": period.Month}).AssertRedirect("/reports/" + itoa(report.ID))
	c.AssertDatabaseHas("client_reports", db.Values{"id": report.ID, "note": "A quiet month. **Next:** replace the old switch.", "status": "draft"})

	c.ActingAs(owner).From("/reports/"+itoa(report.ID)).Post("/reports/"+itoa(report.ID)+"/sends", nil).AssertRedirect("/reports/" + itoa(report.ID))
	c.AssertDatabaseHas("client_reports", db.Values{"id": report.ID, "status": "sent", "sent_by": owner.ID})
	mails.AssertQueued[reports.ReportMail](func(m reports.ReportMail, _ mail.QueuedEmail) bool {
		return m.Label == period.Label() && strings.HasSuffix(m.URL, "/portal/reports/"+itoa(report.ID)) && len(m.Highlights) == 5
	})

	portal := tests.Page(c.ActingAs(&contact).Get("/portal/reports/"+itoa(report.ID)), "Reports/PortalShow")
	if !strings.Contains(portal.Body, "replace the old switch") || !strings.Contains(portal.Body, "Patched the server") {
		t.Fatalf("the portal showed %s", portal.Body)
	}
	tests.Page(c.ActingAs(&contact).Get("/portal/reports"), "Reports/Portal")
	c.ActingAs(tests.ContactOf(c, tests.Client(c))).Get("/portal/reports/" + itoa(report.ID)).AssertNotFound()

	c.ActingAs(owner).PostJSON("/reports", map[string]any{"client_id": client.ID, "month": period.Month}).AssertInvalid("month")
	c.ActingAs(owner).PutJSON("/reports/"+itoa(report.ID), map[string]any{"note": "Changed"}).AssertInvalid("note")
}

func TestReportsSkipSectionsFollowAssignedClientsAndCanSendThemselves(t *testing.T) {
	c := tests.New(t)
	mails := mailtest.New(c)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, reports.ViewPermission, reports.ManagePermission)
	mine := tests.Client(c)
	theirs := tests.Client(c)
	quiet := tests.Client(c)
	assign(c, owner, mine, tech)
	assign(c, owner, quiet, tech)
	period := busyMonth(t, c, owner, mine)
	busyMonth(t, c, owner, theirs)

	if _, err := callTool(c, owner, "reports_set_options", map[string]any{"skip": []string{"timesheets.hours"}}); err != nil {
		t.Fatal(err)
	}
	generated := runTool(t, c, tech, "reports_generate", map[string]any{"month": period.Month})
	if !strings.Contains(generated, `"created":1`) || !strings.Contains(generated, `"empty":1`) {
		t.Fatalf("reports_generate = %s", generated)
	}
	c.AssertDatabaseMissing("client_reports", db.Values{"client_id": theirs.ID})
	report, err := model.Query[reports.Report]().WhereEq("client_id", mine.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := runTool(t, c, tech, "reports_get", map[string]any{"report_id": report.ID}); strings.Contains(got, "timesheets.hours") || !strings.Contains(got, "support.tickets") {
		t.Fatalf("reports_get = %s", got)
	}
	if _, err := callTool(c, tech, "reports_update", map[string]any{"report_id": report.ID, "note": "All good."}); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(c, tech, "reports_generate", map[string]any{"client_id": theirs.ID, "month": period.Month}); err == nil {
		t.Error("reports_generate made a report for a client they aren't assigned to")
	}
	if _, err := callTool(c, tech, "reports_send", map[string]any{"report_id": report.ID}); err != nil {
		t.Fatal(err)
	}
	mails.AssertQueuedTimes[reports.ReportMail](1)
	if _, err := callTool(c, tech, "reports_send", map[string]any{"report_id": report.ID}); err == nil {
		t.Error("a sent report was sent again")
	}
	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID) + "/reports").AssertNotFound()

	if _, err := callTool(c, owner, "reports_set_options", map[string]any{"auto_send": true}); err != nil {
		t.Fatal(err)
	}
	clients, err := model.Query[models.Client]().Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	result, err := reports.GenerateAll(c.Context(), period, clients, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 1 || result.Sent != 1 {
		t.Fatalf("generating for everyone did %+v, want the other busy client's report made and sent", result)
	}
	mails.AssertQueuedTimes[reports.ReportMail](2)
	if dashboard := c.ActingAs(owner).Get("/"); strings.Contains(dashboard.Body, "Client reports to send") {
		t.Error("the dashboard listed drafts when every report was sent")
	}
}
