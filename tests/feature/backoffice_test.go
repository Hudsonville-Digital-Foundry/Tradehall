package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/modules/backoffice"
	"tradehall/tests"
)

func TestOwnersKeepAccountsAndCostsAndSeeTheBudget(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	today := date.Today(c.Context())

	c.ActingAs(owner).Get("/backoffice").AssertOK()
	c.ActingAs(owner).PostJSON("/backoffice/accounts", map[string]any{
		"name": "DigitalOcean", "url": "https://cloud.digitalocean.com", "login_email": "ops@example.com", "two_factor": "1Password",
	}).AssertRedirectContains("/backoffice/accounts/")
	account, err := model.Query[backoffice.Account]().WhereEq("name", "DigitalOcean").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	cost := func(values map[string]any) {
		body := map[string]any{
			"account_id": account.ID, "name": "Portal droplet", "category": "hosting", "amount": "18.00", "cadence": "monthly",
			"status": "running", "kind": "overhead",
		}
		for key, value := range values {
			body[key] = value
		}
		c.ActingAs(owner).PostJSON("/backoffice/costs", body).AssertRedirectContains("/backoffice/")
	}
	cost(nil)
	cost(map[string]any{"name": "Spaces", "amount": "5"})
	cost(map[string]any{"account_id": nil, "name": "hudsonvilledigital.com", "category": "domains", "amount": "120", "cadence": "yearly", "next_charge_on": today.AddDays(20).String()})
	cost(map[string]any{"account_id": nil, "name": "Client M365", "category": "software", "amount": "12", "kind": "pass_through", "client_id": client.ID})
	cost(map[string]any{"name": "Tools droplet", "amount": "14.40", "status": "proposed"})
	cost(map[string]any{"name": "Old snapshots", "amount": "2.12", "status": "cut"})
	c.ActingAs(owner).PostJSON("/backoffice/costs", map[string]any{
		"name": "Bad", "category": "nope", "amount": "-1", "cadence": "weekly", "status": "running", "kind": "overhead",
	}).AssertInvalid("category", "amount", "cadence")

	summary, err := backoffice.Summarize(c.Context(), owner)
	if err != nil {
		t.Fatal(err)
	}
	// 18 + 5 + 120/12 + 12 = 45 running; 45 + 14.40 proposed = 59.40; the cut cost counts nowhere.
	if !summary.RunRate.Equal(numeric.MustParse("45")) || !summary.Overhead.Equal(numeric.MustParse("33")) ||
		!summary.PassThrough.Equal(numeric.MustParse("12")) || !summary.Committed.Equal(numeric.MustParse("59.4")) {
		t.Fatalf("summary = %+v", summary)
	}
	if !summary.Net.Equal(numeric.MustParse("-45")) || summary.RevenueGoal.String() != "3000" {
		t.Fatalf("net and goal = %s, %s", summary.Net, summary.RevenueGoal)
	}

	page := tests.Page(c.ActingAs(owner).Get("/backoffice"), "Backoffice/Budget")
	if !strings.Contains(page.Body, "hudsonvilledigital.com") || page.Prop[string]("summary.run_rate") != "45.00" {
		t.Fatalf("the budget page showed %s", page.Body)
	}
	tests.Page(c.ActingAs(owner).Get("/backoffice/accounts/"+itoa(account.ID)), "Backoffice/AccountShow")
	if dashboard := c.ActingAs(owner).Get("/"); !strings.Contains(dashboard.Body, "Business renewals") {
		t.Fatal("the dashboard didn't list the renewal coming")
	}

	c.ActingAs(owner).Delete("/backoffice/accounts/" + itoa(account.ID)).AssertRedirect("/backoffice/accounts")
	c.AssertDatabaseHas("backoffice_costs", db.Values{"name": "Portal droplet", "account_id": nil})

	staff := tests.StaffWith(c)
	c.ActingAs(staff).Get("/backoffice").AssertForbidden()
	c.ActingAs(staff).PostJSON("/backoffice/accounts", map[string]any{"name": "Nope"}).AssertForbidden()
}

func TestTheForecastChargesYearlyCostsInTheirMonthAndSkipsCutOnes(t *testing.T) {
	c := tests.New(t)
	first := date.Today(c.Context())
	first.Day = 1
	renews := first.AddMonths(2)
	starts := first.AddMonths(3)
	costs := []backoffice.Cost{
		{Name: "Droplet", Amount: numeric.MustParse("18"), Cadence: backoffice.Monthly, Status: backoffice.Running},
		{Name: "Domain", Amount: numeric.MustParse("120"), Cadence: backoffice.Yearly, Status: backoffice.Running, NextChargeOn: &renews},
		{Name: "Insurance", Amount: numeric.MustParse("50"), Cadence: backoffice.Monthly, Status: backoffice.Planned, StartsOn: &starts},
		{Name: "Laptop", Amount: numeric.MustParse("900"), Cadence: backoffice.OneTime, Status: backoffice.Proposed, NextChargeOn: &starts},
		{Name: "Snapshots", Amount: numeric.MustParse("2"), Cadence: backoffice.Monthly, Status: backoffice.Cut},
	}
	months := backoffice.Forecast(c.Context(), costs, numeric.MustParse("100"), 15)
	want := map[int][2]string{0: {"18.00", "18.00"}, 2: {"138.00", "138.00"}, 3: {"18.00", "968.00"}, 4: {"18.00", "68.00"}, 14: {"138.00", "188.00"}}
	for i, pair := range want {
		if months[i].Running.String() != pair[0] || months[i].Committed.String() != pair[1] {
			t.Errorf("month %d = %+v, want running %s and committed %s", i, months[i], pair[0], pair[1])
		}
	}
	if months[3].Net.String() != "-868.00" {
		t.Errorf("net = %s", months[3].Net)
	}
}

func TestImportingCostsAddsAccountsAndUpdatesOrSavesNothing(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	bad := "Name,Vendor,Amount,Billing,Client\nOK,Cloudflare,10,yearly,\nNo amount,Cloudflare,,monthly,\nWeekly,Twilio,1,weekly,\nFor ghost,DO,1,monthly,Nobody\n"
	res := c.ActingAs(owner).PostJSON("/backoffice/imports", map[string]any{"csv": bad})
	res.AssertInvalid("csv")
	for _, row := range []string{"Row 3", "Row 4", "Row 5"} {
		if !strings.Contains(res.Body, row) {
			t.Fatalf("the import didn't list %s: %s", row, res.Body)
		}
	}
	c.AssertDatabaseCount("backoffice_costs", 0)

	good := "Item,Vendor,Category,Amount,Frequency,Status,Type,Client,Renews\n" +
		"Portal droplet,DigitalOcean,hosting,$18.00,Monthly,Running,Overhead,,\n" +
		"tcb.games,Namecheap,domains,128.70,annual,running,pass-through," + client.Name + ",12/1/2027\n" +
		"Phone line,UniFi Talk,phone,9.99,mo,deferred,,,\n"
	c.ActingAs(owner).PostJSON("/backoffice/imports", map[string]any{"csv": good}).AssertRedirect("/backoffice/costs")
	c.AssertDatabaseCount("backoffice_costs", 3)
	c.AssertDatabaseCount("backoffice_accounts", 3)
	c.AssertDatabaseHas("backoffice_costs", db.Values{"name": "tcb.games", "kind": "pass_through", "client_id": client.ID, "cadence": "yearly", "next_charge_on": "2027-12-01"})

	imported, err := callTool(c, owner, "backoffice_import_costs", map[string]any{"csv": "Name,Account,Amount,Status\nPortal droplet,digitalocean,24,running\n"})
	if err != nil {
		t.Fatal(err)
	}
	if result := imported.(backoffice.Imported); result.Updated != 1 || result.Added != 0 || result.AccountsAdded != 0 {
		t.Fatalf("backoffice_import_costs did %+v", result)
	}
	c.AssertDatabaseHas("backoffice_costs", db.Values{"name": "Portal droplet", "amount": "24.00", "category": "hosting"})
}

func TestBackOfficeToolsAndRenewalReminders(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	today := date.Today(c.Context())

	created, err := callTool(c, owner, "backoffice_create_account", map[string]any{"name": "Cloudflare", "two_factor": "YubiKey"})
	if err != nil {
		t.Fatal(err)
	}
	accountID := created.(map[string]any)["account"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, owner, "backoffice_create_cost", map[string]any{"name": "No amount"}); err == nil {
		t.Error("backoffice_create_cost added a cost with no amount")
	}
	if _, err := callTool(c, owner, "backoffice_create_cost", map[string]any{"name": "Ghost", "amount": 1, "account_id": 999}); err == nil {
		t.Error("backoffice_create_cost used an account that doesn't exist")
	}
	made, err := callTool(c, owner, "backoffice_create_cost", map[string]any{
		"name": "example.com", "account_id": accountID, "category": "domains", "amount": "10.44", "cadence": "yearly",
		"next_charge_on": today.AddDays(30).String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	costID := made.(map[string]any)["cost"].(map[string]any)["id"].(int64)
	if _, err := callTool(c, owner, "backoffice_update_account", map[string]any{"account_id": accountID, "paid_with": "Card ending 4242"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("backoffice_accounts", db.Values{"id": accountID, "two_factor": "YubiKey", "paid_with": "Card ending 4242"})

	if listed := runTool(t, c, owner, "backoffice_list_costs", map[string]any{"due_within_days": 30}); !strings.Contains(listed, "example.com") {
		t.Fatalf("backoffice_list_costs = %s", listed)
	}
	if listed := runTool(t, c, owner, "backoffice_list_costs", map[string]any{"status": "cut"}); strings.Contains(listed, "example.com") {
		t.Fatalf("backoffice_list_costs status cut = %s", listed)
	}
	if got := runTool(t, c, owner, "backoffice_get_account", map[string]any{"account_id": accountID}); !strings.Contains(got, "example.com") {
		t.Fatalf("backoffice_get_account = %s", got)
	}
	if got := runTool(t, c, owner, "backoffice_summary", map[string]any{"forecast_months": 3}); !strings.Contains(got, `"run_rate":"0.87"`) || !strings.Contains(got, "forecast") {
		t.Fatalf("backoffice_summary = %s", got)
	}
	runTool(t, c, owner, "backoffice_list_accounts", nil)
	runTool(t, c, owner, "backoffice_get_cost", map[string]any{"cost_id": costID})

	remind := func() int {
		sent, err := backoffice.Remind(c.Context())
		if err != nil {
			t.Fatal(err)
		}
		return sent
	}
	if sent := remind(); sent != 1 {
		t.Fatalf("thirty days out sent %d", sent)
	}
	if sent := remind(); sent != 0 {
		t.Fatalf("a second run the same day sent %d", sent)
	}
	c.Travel(23 * 24 * time.Hour)
	if sent := remind(); sent != 1 {
		t.Fatalf("seven days out sent %d", sent)
	}
	c.Travel(8 * 24 * time.Hour)
	if sent := remind(); sent != 0 {
		t.Fatalf("after the renewal passed sent %d", sent)
	}
	c.AssertDatabaseHas("backoffice_costs", db.Values{"id": costID, "next_charge_on": today.AddDays(30).AddYears(1).String(), "reminder": nil})

	if _, err := callTool(c, owner, "backoffice_update_cost", map[string]any{"cost_id": costID, "status": "cut"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("backoffice_costs", db.Values{"id": costID, "status": "cut", "amount": "10.44"})
	staff := tests.StaffWith(c)
	if _, err := callTool(c, staff, "backoffice_summary", nil); err == nil {
		t.Error("staff without the permission read the budget")
	}
}
