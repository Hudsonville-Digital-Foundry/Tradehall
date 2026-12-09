package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"testing"

	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/tools"
	"tradehall/modules/invoicing"
	"tradehall/modules/support"
	"tradehall/tests"
)

func TestTicketsFollowAssignedClients(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "support.tickets.view", "support.tickets.manage")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	ctx := c.Context()
	contact := tests.ContactOf(c, mine)
	other := tests.ContactOf(c, theirs)
	myTicket, err := support.OpenTicket(ctx, mine.ID, contact, "Printer", "Jammed.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}
	theirTicket, err := support.OpenTicket(ctx, theirs.ID, other, "Wi-Fi", "Down.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(tech).Get("/tickets").AssertOK().
		AssertProp("tickets.0.id", float64(myTicket.ID)).
		AssertPropMissing("tickets.1")
	c.ActingAs(tech).Get("/tickets/" + itoa(myTicket.ID)).AssertOK()
	c.ActingAs(tech).Get("/tickets/" + itoa(theirTicket.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/search?q=Wi-Fi").AssertJSONPath("results", []any{})
	c.ActingAs(tech).Post("/tickets", url.Values{
		"client_id": {itoa(theirs.ID)}, "subject": {"Hello"}, "body": {"Hi."}, "priority": {"normal"},
	}).AssertInvalid("client_id")

	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, tech, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}
	listed, err := call("support_list_tickets", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if tickets := listed.(map[string]any)["tickets"].([]support.Ticket); len(tickets) != 1 || tickets[0].ID != myTicket.ID {
		t.Errorf("support_list_tickets found %v", tickets)
	}
	if _, err := call("support_get_ticket", map[string]any{"ticket_id": theirTicket.ID}); err == nil {
		t.Error("support_get_ticket should not find a ticket for a client they aren't assigned to")
	}
	if _, err := call("support_reply", map[string]any{"ticket_id": theirTicket.ID, "body": "On it."}); err == nil {
		t.Error("support_reply should not reach a ticket for a client they aren't assigned to")
	}
	if _, err := call("support_open_ticket", map[string]any{"client_id": theirs.ID, "subject": "Hi", "body": "Hi."}); err == nil {
		t.Error("support_open_ticket should not open a ticket for a client they aren't assigned to")
	}

	c.ActingAs(owner).Get("/tickets").AssertProp("tickets.1.id", float64(myTicket.ID))
}

func TestInvoicesFollowAssignedClients(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "invoicing.invoices.view", "invoicing.invoices.manage")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	ctx := c.Context()
	myInvoice := issue(t, c, mine)
	theirInvoice := issue(t, c, theirs)

	c.ActingAs(tech).Get("/invoices").AssertOK().
		AssertProp("invoices.0.id", float64(myInvoice.ID)).
		AssertPropMissing("invoices.1").
		AssertProp("outstanding", "190.00")
	c.ActingAs(tech).Get("/invoices/" + itoa(myInvoice.ID)).AssertOK()
	c.ActingAs(tech).Get("/invoices/" + itoa(theirInvoice.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID) + "/invoices").AssertNotFound()
	c.ActingAs(tech).Get("/search?q="+url.QueryEscape(theirInvoice.Number)).AssertJSONPath("results", []any{})
	c.ActingAs(tech).PostJSON("/invoices", map[string]any{
		"client_id": theirs.ID, "issued_on": "2026-12-01", "due_on": "2026-12-31",
		"lines": []map[string]any{{"description": "Work", "quantity": "1", "unit_price": "10"}},
	}).AssertInvalid("client_id")

	registry := core.RegistryFrom(ctx)
	call := func(tool string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(ctx, tech, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}
	listed, err := call("invoicing_list_invoices", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if invoices := listed.(map[string]any)["invoices"].([]invoicing.Invoice); len(invoices) != 1 || invoices[0].ID != myInvoice.ID {
		t.Errorf("invoicing_list_invoices found %v", invoices)
	}
	if _, err := call("invoicing_get_invoice", map[string]any{"invoice_id": theirInvoice.ID}); err == nil {
		t.Error("invoicing_get_invoice should not find another client's invoice")
	}
	if _, err := call("invoicing_void_invoice", map[string]any{"invoice_id": theirInvoice.ID}); err == nil {
		t.Error("invoicing_void_invoice should not reach another client's invoice")
	}
	still, err := model.Find[invoicing.Invoice](ctx, theirInvoice.ID)
	if err != nil || still.Status != invoicing.Open {
		t.Errorf("their invoice is %v (%v)", still.Status, err)
	}
}
