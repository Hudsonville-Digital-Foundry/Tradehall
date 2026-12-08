package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
	"tradehall/modules/invoicing"
	"tradehall/modules/projects"
	"tradehall/tests"
)

func issue(t *testing.T, c *laraveltest.Client, client *models.Client) invoicing.Invoice {
	t.Helper()

	today := date.Today(c.Context())
	invoice, err := invoicing.Issue(c.Context(), invoicing.Draft{
		ClientID: client.ID,
		IssuedOn: today,
		DueOn:    today.AddDays(30),
		Lines:    []invoicing.Line{{Description: "Tune-up", Quantity: numeric.MustParse("2"), UnitPrice: numeric.MustParse("95.00")}},
	})
	if err != nil {
		t.Fatal(err)
	}

	return invoice
}

func TestIssuingAnInvoiceTotalsItsLines(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)

	c.ActingAs(tests.Owner(c)).PostJSON("/invoices", map[string]any{
		"client_id": client.ID,
		"issued_on": "2026-12-01",
		"due_on":    "2026-12-31",
		"lines": []map[string]string{
			{"description": "Managed IT, 5 seats", "quantity": "5", "unit_price": "45.00"},
			{"description": "Firewall license", "quantity": "1", "unit_price": "19.99"},
		},
	}).AssertRedirectContains("/invoices/")

	invoice, err := model.Query[invoicing.Invoice]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !invoice.Total.Equal(numeric.MustParse("244.99")) || invoice.Status != invoicing.Open {
		t.Errorf("invoice totals %s and is %q, want 244.99 and open", invoice.Total, invoice.Status)
	}
	c.AssertDatabaseCount("invoice_lines", 2)
}

func TestAnInvoiceNeedsAtLeastOneLineAndADueDateAfterIssue(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)

	c.ActingAs(tests.Owner(c)).PostJSON("/invoices", map[string]any{
		"client_id": client.ID,
		"issued_on": "2026-12-01",
		"due_on":    "2026-11-01",
	}).AssertInvalid("lines", "due_on")
}

func TestViewersCannotIssueInvoices(t *testing.T) {
	c := tests.New(t)
	viewer := tests.StaffWith(c, "invoicing.invoices.view")

	c.ActingAs(viewer).Get("/invoices").AssertOK()
	c.ActingAs(viewer).Get("/invoices/create").AssertForbidden()
}

func TestContactsSeeOnlyTheirOwnInvoices(t *testing.T) {
	c := tests.New(t)
	mine := tests.Client(c)
	contact := tests.ContactOf(c, mine)
	theirs := issue(t, c, tests.Client(c))
	own := issue(t, c, mine)

	c.ActingAs(contact).Get(fmt.Sprintf("/portal/invoices/%d", own.ID)).AssertOK()
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/invoices/%d", theirs.ID)).AssertNotFound()
	c.ActingAs(contact).Get(fmt.Sprintf("/invoices/%d/print", theirs.ID)).AssertNotFound()
}

// A milestone is billed through core, lands on the client's next invoice, and is marked paid when
// that invoice is paid, without either module touching the other's tables.
func TestAPaidInvoiceMarksItsMilestonePaid(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	project := projects.Project{ClientID: client.ID, Name: "Network refresh"}
	if err := model.Create(c.Context(), &project); err != nil {
		t.Fatal(err)
	}
	milestone := projects.Milestone{ProjectID: project.ID, Name: "Site survey", Amount: numeric.MustParse("350.00")}
	if err := model.Create(c.Context(), &milestone); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).Post(fmt.Sprintf("/milestones/%d/completion", milestone.ID), nil).AssertRedirectContains("/projects/")
	c.ActingAs(owner).Post(fmt.Sprintf("/clients/%d/invoices", client.ID), nil).AssertRedirectContains("/invoices/")

	invoice, err := model.Query[invoicing.Invoice]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !invoice.Total.Equal(numeric.MustParse("350.00")) {
		t.Fatalf("the invoice totals %s, want 350.00", invoice.Total)
	}

	c.ActingAs(owner).PostJSON(fmt.Sprintf("/invoices/%d/payments", invoice.ID), map[string]any{"method": "check"}).AssertRedirectContains("/invoices/")

	paid, err := model.Find[projects.Milestone](c.Context(), milestone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidAt == nil {
		t.Error("the milestone wasn't marked paid")
	}
}

func TestRecurringInvoicesIssueWhenDue(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	today := date.Today(c.Context())

	_, err := invoicing.StartPlan(c.Context(), invoicing.Plan{
		ClientID: client.ID,
		Interval: invoicing.Monthly,
		StartsOn: today,
		DueDays:  15,
		Lines:    []invoicing.PlanLine{{Description: "Managed IT", Quantity: numeric.MustParse("8"), UnitPrice: numeric.MustParse("45.00")}},
	})
	if err != nil {
		t.Fatal(err)
	}

	c.Command("invoicing:recur").AssertSuccessful()
	c.Command("invoicing:recur").AssertSuccessful()

	c.AssertDatabaseCount("invoices", 1)
	c.AssertDatabaseHas("recurring_invoices", map[string]any{"next_on": today.AddMonths(1)})
}
