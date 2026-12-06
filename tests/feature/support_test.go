package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/modules/support"
	"tradehall/tests"
)

func openTicket(t *testing.T, c *laraveltest.Client) (*models.Client, *models.User, support.Ticket) {
	t.Helper()

	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	ticket, err := support.OpenTicket(c.Context(), client.ID, contact, "Wi-Fi drops", "It keeps dropping.", support.Normal)
	if err != nil {
		t.Fatal(err)
	}

	return client, contact, ticket
}

func ticketStatus(t *testing.T, c *laraveltest.Client, id int64) support.Status {
	t.Helper()

	ticket, err := model.Find[support.Ticket](c.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return ticket.Status
}

func TestContactsOpenTicketsFromThePortal(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)

	c.ActingAs(contact).Post("/portal/tickets", url.Values{
		"subject":  {"Email is down"},
		"body":     {"Nobody can send email."},
		"priority": {"urgent"},
	}).AssertRedirectContains("/")

	ticket, err := model.Query[support.Ticket]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Status != support.StatusOpen {
		t.Errorf("status is %q, want open", ticket.Status)
	}
	c.AssertDatabaseHas("ticket_replies", db.Values{"ticket_id": ticket.ID, "body": "Nobody can send email."})
}

func TestAStaffReplyWaitsOnTheClientAndAClientReplyReopens(t *testing.T) {
	c := tests.New(t)
	staff := tests.Owner(c)
	_, contact, ticket := openTicket(t, c)

	c.ActingAs(staff).Post(fmt.Sprintf("/tickets/%d/replies", ticket.ID), url.Values{"body": {"Try restarting the router."}}).AssertRedirectContains("/")
	if status := ticketStatus(t, c, ticket.ID); status != support.StatusWaiting {
		t.Errorf("after a staff reply the status is %q, want waiting", status)
	}

	c.ActingAs(contact).Post(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID), url.Values{"body": {"Still down."}}).AssertRedirectContains("/")
	if status := ticketStatus(t, c, ticket.ID); status != support.StatusOpen {
		t.Errorf("after a client reply the status is %q, want open", status)
	}
}

func TestInternalNotesStayOutOfThePortal(t *testing.T) {
	c := tests.New(t)
	staff := tests.Owner(c)
	_, contact, ticket := openTicket(t, c)

	c.ActingAs(staff).Post(fmt.Sprintf("/tickets/%d/replies", ticket.ID), url.Values{
		"body":     {"Their ISP owes us a call back."},
		"internal": {"true"},
	}).AssertRedirectContains("/")
	if status := ticketStatus(t, c, ticket.ID); status != support.StatusOpen {
		t.Errorf("an internal note changed the status to %q", status)
	}

	portal := c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d", ticket.ID))
	tests.Page(portal, "Support/Portal/Show")
	if replies := portal.Prop[[]any]("replies"); len(replies) != 1 {
		t.Errorf("the portal shows %d replies, want 1", len(replies))
	}

	staffView := c.ActingAs(staff).Get(fmt.Sprintf("/tickets/%d", ticket.ID))
	if replies := staffView.Prop[[]any]("replies"); len(replies) != 2 {
		t.Errorf("staff see %d replies, want 2", len(replies))
	}
}

func TestContactsCannotSeeOtherClientsTickets(t *testing.T) {
	c := tests.New(t)
	_, _, ticket := openTicket(t, c)
	stranger := tests.ContactOf(c, tests.Client(c))

	c.ActingAs(stranger).Get(fmt.Sprintf("/portal/tickets/%d", ticket.ID)).AssertNotFound()
	c.ActingAs(stranger).Post(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID), url.Values{"body": {"Hello?"}}).AssertNotFound()
	c.ActingAs(stranger).Get(fmt.Sprintf("/tickets/%d", ticket.ID)).AssertForbidden()
}

func TestTicketsCanOnlyBeAssignedToStaff(t *testing.T) {
	c := tests.New(t)
	staff := tests.Owner(c)
	_, contact, ticket := openTicket(t, c)
	path := fmt.Sprintf("/tickets/%d", ticket.ID)

	c.ActingAs(staff).From(path).Patch(path, url.Values{
		"status": {"open"}, "priority": {"high"}, "assignee_id": {strconv.FormatInt(contact.ID, 10)},
	}).AssertRedirectBackWithErrors("assignee_id")

	c.ActingAs(staff).Patch(path, url.Values{
		"status": {"closed"}, "priority": {"high"}, "assignee_id": {strconv.FormatInt(staff.ID, 10)},
	}).AssertRedirectContains("/")

	updated, err := model.Find[support.Ticket](c.Context(), ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != support.StatusClosed || updated.AssigneeID == nil || *updated.AssigneeID != staff.ID {
		t.Errorf("ticket is %q assigned to %v, want closed and assigned to %d", updated.Status, updated.AssigneeID, staff.ID)
	}
}
