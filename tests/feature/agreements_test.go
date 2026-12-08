package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/modules/agreements"
	"tradehall/modules/invoicing"
	"tradehall/modules/timesheets"
	"tradehall/tests"
)

var agreementsJanuary = time.Date(2027, 1, 1, 14, 0, 0, 0, time.UTC)

func essentialsPlan(t *testing.T, c *laraveltest.Client) agreements.Plan {
	t.Helper()
	c.ActingAs(tests.Owner(c)).PostJSON("/settings/agreements/plans", map[string]any{
		"name": "Essentials", "description": "Help desk, patching, backups.", "pricing": "per_user",
		"price": "65.00", "included_hours": "2", "active": true,
	}).AssertRedirect("/settings/agreements")
	plan, err := model.Query[agreements.Plan]().WhereEq("name", "Essentials").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return plan
}

func startEssentials(t *testing.T, c *laraveltest.Client, client *models.Client, plan agreements.Plan) agreements.Agreement {
	t.Helper()
	c.ActingAs(tests.Owner(c)).PostJSON("/agreements", map[string]any{
		"client_id": client.ID, "plan_id": plan.ID, "name": "Essentials", "pricing": "per_user", "price": "65.00",
		"quantity": 8, "included_hours": "2", "starts_on": "2027-01-01",
		"lines": []map[string]any{{"description": "Cloud backup, 1 TB", "quantity": "1", "unit_price": "20.00"}},
	}).AssertRedirectContains("/agreements/")
	agreement, err := model.Query[agreements.Agreement]().With("lines").WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return agreement
}

func logHours(t *testing.T, c *laraveltest.Client, client *models.Client, hours, what string) {
	t.Helper()
	if _, err := timesheets.Log(c.Context(), tests.Owner(c), client.ID, date.Today(c.Context()), numeric.MustParse(hours), what); err != nil {
		t.Fatal(err)
	}
}

func invoiceLines(t *testing.T, c *laraveltest.Client, invoiceID int64) []invoicing.InvoiceLine {
	t.Helper()
	lines, err := model.Query[invoicing.InvoiceLine]().WhereEq("invoice_id", invoiceID).OrderBy("id").Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return lines
}

// same compares a decimal, or its JSON string, by value: SQLite keeps no column scale.
func same(got any, want string) bool {
	var text string
	switch v := got.(type) {
	case numeric.Decimal:
		text = v.String()
	case string:
		text = v
	default:
		return false
	}
	n, err := numeric.Parse(text)

	return err == nil && n.Cmp(numeric.MustParse(want)) == 0
}

func TestAgreementsNeedTheirPermissions(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)

	c.Get("/agreements").AssertRedirect("/login")
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/agreements").AssertForbidden()
	c.ActingAs(tests.ContactOf(c, client)).Get("/agreements").AssertForbidden()
	viewer := tests.StaffWith(c, "agreements.agreements.view")
	c.ActingAs(viewer).Get("/settings/agreements").AssertForbidden()
	c.ActingAs(viewer).PostJSON("/agreements", map[string]any{
		"client_id": client.ID, "name": "Essentials", "pricing": "flat", "price": "100", "starts_on": "2027-01-01",
	}).AssertForbidden()
	c.AssertDatabaseCount("agreements", 0)

	tests.Page(c.ActingAs(viewer).Get("/agreements"), "Agreements/Index")
	tests.Page(c.ActingAs(viewer).Get("/clients/"+itoa(client.ID)+"/agreements"), "Agreements/ClientTab")
}

func TestAnAgreementBillsTheMonthWithItsIncludedHours(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(agreementsJanuary.AddDate(0, 0, -10))
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	client := tests.Client(c)
	plan := essentialsPlan(t, c)

	agreement := startEssentials(t, c, client, plan)
	if agreement.NextBillOn == nil || agreement.NextBillOn.String() != "2027-01-01" || len(agreement.Lines) != 1 {
		t.Fatalf("agreement = %+v", agreement)
	}
	if got := agreement.MonthlyAmount(); !same(got, "540") {
		t.Fatalf("monthly amount = %s", got)
	}
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "agreements.agreement_started" })
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "module": "agreements"})

	// Onboarding time before the start counts toward the first bill.
	logHours(t, c, client, "2.5", "Set up the new firewall")
	logHours(t, c, client, "1", "Moved email to Google Workspace")
	res := tests.Page(c.ActingAs(tests.Owner(c)).Get("/agreements/"+itoa(agreement.ID)), "Agreements/Show")
	usage := res.Prop[map[string]any]("agreement")["usage"].(map[string]any)
	if !same(usage["hours"], "3.5") || !same(usage["over"], "1.5") {
		t.Fatalf("usage = %v", usage)
	}

	c.TravelTo(agreementsJanuary)
	bills, err := agreements.BillDue(c.Context(), date.Today(c.Context()))
	if err != nil || len(bills) != 1 {
		t.Fatalf("BillDue = %v, %v", bills, err)
	}
	bill := bills[0]
	if !same(bill.HoursUsed, "3.5") || !same(bill.HoursCovered, "2") || !same(bill.Credit, "250") || bill.InvoiceID == nil {
		t.Fatalf("bill = %+v", bill)
	}

	invoice, err := model.Find[invoicing.Invoice](c.Context(), *bill.InvoiceID)
	if err != nil {
		t.Fatal(err)
	}
	// 8 users at $65 + $20 backup + 3.5 hours at $125 - 2 covered hours.
	if !same(invoice.Total, "727.5") || invoice.IssuedOn.String() != "2027-01-01" {
		t.Fatalf("invoice total %s issued %s", invoice.Total, invoice.IssuedOn)
	}
	lines := invoiceLines(t, c, invoice.ID)
	descriptions := []string{}
	for _, line := range lines {
		descriptions = append(descriptions, line.Description)
	}
	want := "Essentials, January 2027 (per user)|Cloud backup, 1 TB, January 2027|Support hours included in Essentials (2 of 2 hours)"
	got := strings.Join(descriptions, "|")
	for _, part := range strings.Split(want, "|") {
		if !strings.Contains(got, part) {
			t.Fatalf("invoice lines are %q, missing %q", got, part)
		}
	}
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "agreements.agreement_billed" })

	// Nothing more today, and February bills the plan alone.
	if again, err := agreements.BillDue(c.Context(), date.Today(c.Context())); err != nil || len(again) != 0 {
		t.Fatalf("billed again: %v, %v", again, err)
	}
	c.TravelTo(agreementsJanuary.AddDate(0, 1, 0))
	february, err := agreements.BillDue(c.Context(), date.Today(c.Context()))
	if err != nil || len(february) != 1 || february[0].Credit.Sign() != 0 {
		t.Fatalf("February = %+v, %v", february, err)
	}
	feb, err := model.Find[invoicing.Invoice](c.Context(), *february[0].InvoiceID)
	if err != nil || !same(feb.Total, "540") {
		t.Fatalf("February invoice = %+v, %v", feb, err)
	}
	c.AssertDatabaseHas("agreements", db.Values{"id": agreement.ID, "billed_count": 2, "next_bill_on": date.Of(time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC))})
}

func TestEndingAnAgreementStopsItsBills(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(agreementsJanuary)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	client := tests.Client(c)
	agreement := startEssentials(t, c, client, essentialsPlan(t, c))
	if _, err := agreements.BillDue(c.Context(), date.Today(c.Context())); err != nil {
		t.Fatal(err)
	}

	path := "/agreements/" + itoa(agreement.ID)
	c.ActingAs(tests.Owner(c)).From(path).PostJSON(path+"/ending", map[string]any{"ends_on": "2026-12-01"}).
		AssertRedirectBackWithErrors("ends_on")
	c.ActingAs(tests.Owner(c)).PostJSON(path+"/ending", map[string]any{"ends_on": "2027-01-31"}).AssertRedirect(path)
	c.AssertDatabaseHas("agreements", db.Values{"id": agreement.ID, "next_bill_on": nil})
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "agreements.agreement_ended" })

	c.TravelTo(agreementsJanuary.AddDate(0, 1, 0))
	if bills, err := agreements.BillDue(c.Context(), date.Today(c.Context())); err != nil || len(bills) != 0 {
		t.Fatalf("an ended agreement billed: %v, %v", bills, err)
	}
	res := tests.Page(c.ActingAs(tests.Owner(c)).Get("/agreements?status=ended"), "Agreements/Index")
	if len(res.Prop[[]map[string]any]("agreements")) != 1 {
		t.Fatal("the agreement should be listed as ended")
	}
}

func TestChangesApplyFromTheNextBill(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(agreementsJanuary)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	client := tests.Client(c)
	owner := tests.Owner(c)
	agreement := startEssentials(t, c, client, essentialsPlan(t, c))
	if _, err := agreements.BillDue(c.Context(), date.Today(c.Context())); err != nil {
		t.Fatal(err)
	}

	runTool(t, c, owner, "agreements_set_quantity", map[string]any{"agreement_id": agreement.ID, "quantity": 10})
	c.AssertDatabaseHas("agreements", db.Values{"id": agreement.ID, "quantity": 10})
	events.AssertDispatched(func(e catalog.Event) bool {
		before, _ := e.Data["before"].(map[string]any)
		return e.Key == "agreements.agreement_changed" && before != nil && before["quantity"] == 8
	})
	c.AssertDatabaseCount("agreement_lines", 1)

	path := "/agreements/" + itoa(agreement.ID)
	form := map[string]any{
		"client_id": client.ID, "name": "Essentials", "pricing": "flat", "price": "900", "quantity": 10,
		"included_hours": "4", "starts_on": "2027-01-15",
	}
	c.ActingAs(owner).From(path+"/edit").PutJSON(path, form).AssertRedirectBackWithErrors("starts_on")
	form["starts_on"] = "2027-01-01"
	c.ActingAs(owner).PutJSON(path, form).AssertRedirect(path)
	c.AssertDatabaseHas("agreements", db.Values{"id": agreement.ID, "pricing": "flat", "quantity": 1})
	c.AssertDatabaseCount("agreement_lines", 0)

	c.TravelTo(agreementsJanuary.AddDate(0, 1, 0))
	bills, err := agreements.BillDue(c.Context(), date.Today(c.Context()))
	if err != nil || len(bills) != 1 || !same(bills[0].Amount, "900") {
		t.Fatalf("February = %+v, %v", bills, err)
	}
}

func TestClientsSeeTheirPlanInThePortal(t *testing.T) {
	c := tests.New(t)
	c.TravelTo(agreementsJanuary)
	client := tests.Client(c)
	startEssentials(t, c, client, essentialsPlan(t, c))
	logHours(t, c, client, "0.5", "Reset a password")

	res := tests.Page(c.ActingAs(tests.ContactOf(c, client)).Get("/portal/plan"), "Agreements/Portal")
	list := res.Prop[[]map[string]any]("agreements")
	if len(list) != 1 || !same(list[0]["monthly_amount"], "540") || !same(list[0]["usage"].(map[string]any)["hours"], "0.5") {
		t.Fatalf("portal = %v", list)
	}
	if _, leaked := list[0]["notes"]; leaked {
		t.Fatal("staff notes reached the portal")
	}

	other := tests.Client(c)
	res = tests.Page(c.ActingAs(tests.ContactOf(c, other)).Get("/portal/plan"), "Agreements/Portal")
	if len(res.Prop[[]map[string]any]("agreements")) != 0 {
		t.Fatal("another client's plan showed")
	}
	c.ActingAs(tests.Owner(c)).Get("/portal/plan").AssertNotFound()
}
