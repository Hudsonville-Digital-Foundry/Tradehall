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

func TestTheOwnersTourStopsOnceForEachSidebarGroup(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	keys := tourKeys(c, owner)
	if want := "[welcome group.work group.services group.sales group.automation group.admin search settings done]"; fmt.Sprint(keys) != want {
		t.Errorf("the owner's tour is\n%v\nwant\n%v", keys, want)
	}
	if pages := tourPages(c, owner, 1); fmt.Sprint(pages) != "[Clients Support tickets Projects Intake forms Chat Client reports]" {
		t.Errorf("the Work stop lists %v", pages)
	}
	if pages := tourPages(c, owner, 2); fmt.Sprint(pages) != "[Websites Website changes Microsoft 365 Google Workspace 1Password Assets Shopify Domains]" {
		t.Errorf("the Services stop lists %v", pages)
	}

	c.ActingAs(owner).Get("/tour").AssertJSONPathWhere[string]("steps.0.title", func(title string) bool {
		return title != "Welcome" && len(title) > len("Welcome to ")
	})
}

func TestTheTourSkipsPagesTheRoleCantOpen(t *testing.T) {
	c := tests.New(t)
	technician := tests.StaffWith(c, "clients.view", "support.tickets.view")

	if keys := tourKeys(c, technician); fmt.Sprint(keys) != "[welcome group.work search settings done]" {
		t.Errorf("a technician's tour is %v", keys)
	}
	if pages := tourPages(c, technician, 1); fmt.Sprint(pages) != "[Clients Support tickets]" {
		t.Errorf("a technician's Work stop lists %v", pages)
	}
}

// tourPages returns the page titles on one step of the user's tour.
func tourPages(c *laraveltest.Client, user *models.User, step int) []string {
	titles := []string{}
	c.ActingAs(user).Get("/tour").AssertJSONPathWhere[[]any](fmt.Sprintf("steps.%d.pages", step), func(pages []any) bool {
		for _, page := range pages {
			titles = append(titles, fmt.Sprint(page.(map[string]any)["title"]))
		}

		return true
	})

	return titles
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
