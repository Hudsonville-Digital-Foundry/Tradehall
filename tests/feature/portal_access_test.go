package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/support"
	"tradehall/tests"
)

// flaggedContact is a portal login for the client whose contact record has the given flags.
func flaggedContact(t *testing.T, c *laraveltest.Client, client *models.Client, billing, primary bool) *models.User {
	t.Helper()
	user := tests.ContactOf(c, client)
	contact := models.ClientContact{ClientID: client.ID, UserID: &user.ID, Name: user.Name, Email: &user.Email, IsBilling: billing, IsPrimary: primary}
	if err := model.Create(c.Context(), &contact); err != nil {
		t.Fatal(err)
	}

	return user
}

// setPortalAccess saves Settings > Portal access as the owner, one "key=who" per area.
func setPortalAccess(c *laraveltest.Client, choices []string, subBrands ...string) {
	form := url.Values{"access[]": choices, "sub_brands[]": subBrands}
	owner := tests.Owner(c)
	c.ActingAs(owner).Get("/settings/portal-access").AssertOK()
	c.ActingAs(owner).Put("/settings/portal-access", form).AssertOK()
}

func navLabels(c *laraveltest.Client, user *models.User) []string {
	labels := []string{}
	for _, item := range c.ActingAs(user).Get("/portal").AssertOK().Prop[[]core.NavItem]("navigation") {
		labels = append(labels, item.Label)
	}

	return labels
}

func TestEveryContactSeesThePortalUntilItIsNarrowed(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := flaggedContact(t, c, client, false, false)
	invoice := issue(t, c, client)

	c.ActingAs(contact).Get("/portal/invoices").AssertOK().AssertProp("invoices.0.id", float64(invoice.ID))
	c.ActingAs(contact).Get("/portal/tickets").AssertOK()
	if labels := navLabels(c, contact); !slices.Contains(labels, "Invoices") || !slices.Contains(labels, "Support") {
		t.Errorf("nav %v", labels)
	}
	for _, area := range c.ActingAs(tests.Owner(c)).Get("/settings/portal-access").AssertOK().Prop[[]core.PortalArea]("areas") {
		if area.Who != "contacts" || area.SubBrands {
			t.Errorf("%s starts as %q", area.Key, area.Who)
		}
	}
}

func TestPortalAccessNarrowsToBillingAndPrimaryContacts(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	billing := flaggedContact(t, c, client, true, false)
	primary := flaggedContact(t, c, client, false, true)
	other := flaggedContact(t, c, client, false, false)
	invoice := issue(t, c, client)

	setPortalAccess(c, []string{"invoicing.portal.invoices=billing", "support.portal.tickets=primary"})

	c.ActingAs(billing).Get("/portal/invoices").AssertOK().AssertProp("invoices.0.id", float64(invoice.ID))
	c.ActingAs(billing).Get("/portal/invoices/" + itoa(invoice.ID)).AssertOK()
	c.ActingAs(billing).Get("/portal/tickets").AssertNotFound()
	c.ActingAs(primary).Get("/portal/tickets").AssertOK()
	c.ActingAs(primary).Get("/portal/invoices").AssertNotFound()

	c.ActingAs(other).Get("/portal/invoices").AssertNotFound()
	c.ActingAs(other).Get("/portal/invoices/" + itoa(invoice.ID)).AssertNotFound()
	c.ActingAs(other).Get("/invoices/" + itoa(invoice.ID) + "/print").AssertNotFound()
	c.ActingAs(other).Get("/portal/billing").AssertNotFound()
	c.ActingAs(other).Post("/portal/tickets", url.Values{"subject": {"Hi"}, "body": {"Hello"}, "priority": {"normal"}}).AssertNotFound()
	if labels := navLabels(c, other); slices.Contains(labels, "Invoices") || slices.Contains(labels, "Support") {
		t.Errorf("nav %v", labels)
	}
	for _, entry := range c.ActingAs(other).Get("/portal").Prop[[]models.Activity]("activities") {
		if entry.Module == "invoicing" {
			t.Errorf("the portal home shows %q to a contact who can't see invoices", entry.Description)
		}
	}
	if len(c.ActingAs(billing).Get("/portal").Prop[[]models.Activity]("activities")) == 0 {
		t.Error("the billing contact should see the invoice on their portal home")
	}

	setPortalAccess(c, []string{"invoicing.portal.invoices=nobody"})
	c.ActingAs(billing).Get("/portal/invoices").AssertNotFound()
	setPortalAccess(c, []string{"invoicing.portal.invoices=contacts", "support.portal.tickets=contacts"})
	c.ActingAs(other).Get("/portal/invoices").AssertOK()
	c.ActingAs(other).Get("/portal/tickets").AssertOK()
}

func TestParentContactsCanSeeSubBrands(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	parent := tests.Client(c)
	brand := models.Client{Name: "Craft Taproom", ParentID: &parent.ID}
	if err := model.Create(ctx, &brand); err != nil {
		t.Fatal(err)
	}
	todd := flaggedContact(t, c, parent, true, true)
	brandContact := flaggedContact(t, c, &brand, true, true)
	brandTicket, err := support.OpenTicket(ctx, brand.ID, brandContact, "Taps", "Leaking.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	parentTicket, err := support.OpenTicket(ctx, parent.ID, todd, "Wi-Fi", "Down.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(todd).Get("/portal/tickets/" + itoa(brandTicket.ID)).AssertNotFound()

	setPortalAccess(c, []string{"support.portal.tickets=contacts"}, "support.portal.tickets")
	c.ActingAs(todd).Get("/portal/tickets").AssertOK().
		AssertProp("tickets.0.id", float64(parentTicket.ID)).AssertProp("tickets.1.id", float64(brandTicket.ID)).
		AssertProp("brands."+itoa(brand.ID), "Craft Taproom")
	c.ActingAs(todd).Get("/portal/tickets/" + itoa(brandTicket.ID)).AssertOK()
	c.ActingAs(brandContact).Get("/portal/tickets").AssertOK().
		AssertProp("tickets.0.id", float64(brandTicket.ID)).AssertPropMissing("tickets.1")
	c.ActingAs(brandContact).Get("/portal/tickets/" + itoa(parentTicket.ID)).AssertNotFound()
	for _, area := range c.ActingAs(tests.Owner(c)).Get("/settings/portal-access").Prop[[]core.PortalArea]("areas") {
		if area.SubBrands != (area.Key == "support.portal.tickets") {
			t.Errorf("%s reaches sub-brands: %v", area.Key, area.SubBrands)
		}
	}
}

func TestPortalAccessHasTools(t *testing.T) {
	c := tests.New(t)
	ctx := c.Context()
	client := tests.Client(c)
	other := flaggedContact(t, c, client, false, false)
	owner := tests.Owner(c)
	registry := core.RegistryFrom(ctx)
	call := func(user *models.User, tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, user, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}

	if _, err := call(owner, "clients_set_portal_access", map[string]any{"key": "projects.portal.projects", "who": "billing"}); err != nil {
		t.Fatal(err)
	}
	if _, err := call(owner, "clients_set_portal_access", map[string]any{"key": "nope", "who": "billing"}); err == nil {
		t.Error("an unknown key should be refused")
	}
	got, err := call(owner, "clients_get_portal_access", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, area := range got.(map[string]any)["areas"].([]core.PortalArea) {
		if area.Key == "projects.portal.projects" && area.Who != "billing" {
			t.Errorf("projects are %q", area.Who)
		}
	}
	c.ActingAs(other).Get("/portal/projects").AssertNotFound()
	if _, err := call(tests.StaffWith(c, "clients.view"), "clients_get_portal_access", map[string]any{}); err == nil {
		t.Error("reading portal access should need roles.manage")
	}
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/settings/portal-access").AssertForbidden()
}
