package feature_test

import (
	"fmt"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"

	"tradehall/core/models"
	"tradehall/tests"
)

// tourKeys returns the keys of the user's welcome tour, in order.
func tourKeys(c *laraveltest.Client, user *models.User) []string {
	keys := []string{}
	c.ActingAs(user).Get("/tour").AssertOK().AssertJSONPathWhere[[]any]("steps", func(steps []any) bool {
		for _, step := range steps {
			keys = append(keys, fmt.Sprint(step.(map[string]any)["key"]))
		}

		return true
	})

	return keys
}

func TestTheOwnersTourStopsAtEveryPageInSidebarOrder(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	keys := tourKeys(c, owner)
	want := []string{
		"welcome", "clients", "support.tickets", "projects.projects", "forms.forms", "chat.chat", "reports.reports",
		"websites.websites", "websites.changes", "m365.tenants", "workspace.customers", "onepassword.accounts", "assets.assets", "shopify.stores", "domains.domains",
		"leads.leads", "leads.partners", "booking.appointments", "assessments.checkups", "proposals.proposals", "invoicing.quotes", "contracts.contracts", "agreements.agreements", "invoicing.invoices",
		"agents.agents", "automations.automations", "backoffice.budget", "monitoring.monitoring", "search", "settings", "done",
	}
	if fmt.Sprint(keys) != fmt.Sprint(want) {
		t.Errorf("the owner's tour is\n%v\nwant\n%v", keys, want)
	}

	c.ActingAs(owner).Get("/tour").AssertJSONPathWhere[string]("steps.0.title", func(title string) bool {
		return title != "Welcome" && len(title) > len("Welcome to ")
	})
}

func TestTheTourSkipsPagesTheRoleCantOpen(t *testing.T) {
	c := tests.New(t)
	technician := tests.StaffWith(c, "clients.view", "support.tickets.view")

	keys := tourKeys(c, technician)
	if fmt.Sprint(keys) != "[welcome clients support.tickets search settings done]" {
		t.Errorf("a technician's tour is %v", keys)
	}
}

func TestClientContactsGetThePortalTour(t *testing.T) {
	c := tests.New(t)
	contact := tests.ContactOf(c, tests.Client(c))

	keys := tourKeys(c, contact)
	for _, staffOnly := range []string{"clients", "search", "chat.chat", "agents.agents", "support.tickets"} {
		if slices.Contains(keys, staffOnly) {
			t.Errorf("a contact's tour has the staff step %q: %v", staffOnly, keys)
		}
	}
	// No domains of theirs and no Stripe account, so neither page is in their menu or their tour.
	for _, hidden := range []string{"domains.domains", "stripe.billing"} {
		if slices.Contains(keys, hidden) {
			t.Errorf("a contact's tour stops at %q, which isn't in their menu: %v", hidden, keys)
		}
	}
	if keys[0] != "welcome" || !slices.Contains(keys, "support.support") || keys[len(keys)-1] != "done" {
		t.Errorf("a contact's tour is %v", keys)
	}
}

func TestTheTourRemembersHowFarEachPersonGot(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	other := tests.StaffWith(c, "clients.view")

	if progress := c.ActingAs(owner).Get("/").Prop[map[string]any]("tour"); progress["status"] != "" {
		t.Errorf("someone who never saw the tour has %v", progress)
	}

	c.ActingAs(owner).PutJSON("/tour", map[string]any{"status": "dismissed", "step": "invoicing.invoices"}).AssertNoContent()

	progress := c.ActingAs(owner).Get("/").Prop[map[string]any]("tour")
	if progress["status"] != "dismissed" || progress["step"] != "invoicing.invoices" {
		t.Errorf("after closing the tour the owner has %v", progress)
	}
	if theirs := c.ActingAs(other).Get("/").Prop[map[string]any]("tour"); theirs["status"] != "" {
		t.Errorf("another user got the owner's progress: %v", theirs)
	}

	c.ActingAs(owner).PutJSON("/tour", map[string]any{"status": "finished"}).AssertInvalid("status")
	c.ActingAs(owner).PutJSON("/tour", map[string]any{"status": "open", "step": "<script>"}).AssertInvalid("step")
}
