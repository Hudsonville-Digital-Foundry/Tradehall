package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/impersonation"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/support"
	"tradehall/tests"
)

// signIn signs the user in with their password, so later requests share one browser session.
func signIn(c *laraveltest.Client, user *models.User) {
	c.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertAuthenticatedAs(user)
}

func viewAs(c *laraveltest.Client, contact *models.User) *laraveltest.Client {
	c.Post("/settings/users/"+itoa(contact.ID)+"/impersonation", url.Values{
		"reason": {"Checking the invoice they asked about"}, "password": {"password"},
	}).AssertRedirect("/portal").AssertAuthenticatedAs(contact)

	return c
}

func TestStaffViewThePortalAsAContactReadOnly(t *testing.T) {
	c := tests.New(t)
	staff := tests.StaffWith(c, access.Impersonate, "clients.view")
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	signIn(c, staff)
	start := "/settings/users/" + itoa(contact.ID) + "/impersonation"

	c.Post(start, url.Values{"reason": {"Checking"}, "password": {"wrong"}}).AssertInvalid("password").AssertAuthenticatedAs(staff)
	c.Post(start, url.Values{"password": {"password"}}).AssertInvalid("reason")
	viewAs(c, contact)

	c.AssertDatabaseHas("impersonations", db.Values{
		"impersonator_id": staff.ID, "user_id": contact.ID, "client_id": client.ID, "mode": "view",
		"reason": "Checking the invoice they asked about", "ended_at": nil,
	})
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "user_id": staff.ID, "visible_to_client": false})

	banner := c.Get("/portal").AssertOK().Prop[map[string]any]("impersonation")
	if c.Get("/portal").Prop[any]("tour") != nil {
		t.Error("the contact's welcome tour shouldn't open for staff viewing as them")
	}
	if banner["contact_name"] != contact.Name || banner["client_name"] != client.Name || banner["mode"] != "view" || banner["can_act"] != false {
		t.Errorf("the banner is %v", banner)
	}

	c.From("/portal").Post("/portal/tickets", url.Values{"subject": {"Hi"}, "body": {"Test"}, "priority": {"normal"}}).
		AssertInvalid("impersonation")
	c.AssertDatabaseCount("tickets", 0)
	c.Get("/settings/password").AssertForbidden()

	c.Delete("/impersonation").AssertRedirect("/clients/" + itoa(client.ID)).AssertAuthenticatedAs(staff)
	c.AssertDatabaseHas("impersonations", db.Values{"user_id": contact.ID, "ended_by": impersonation.Returned})
	if c.Get("/clients/" + itoa(client.ID)).AssertOK().Prop[any]("impersonation") != nil {
		t.Error("the banner should go once staff are back")
	}
}

func TestOnlyStaffWithThePermissionViewAsAContact(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	form := url.Values{"reason": {"Checking"}, "password": {"password"}}

	signIn(c, tests.StaffWith(c, "clients.view", access.Users))
	c.Post("/settings/users/"+itoa(contact.ID)+"/impersonation", form).AssertForbidden()

	viewer := tests.StaffWith(c, access.Impersonate, "clients.view")
	other := tests.StaffWith(c, "clients.view")
	c.Post("/logout", nil)
	signIn(c, viewer)
	c.Post("/settings/users/"+itoa(other.ID)+"/impersonation", form).AssertNotFound().AssertAuthenticatedAs(viewer)

	c.ActingAs(contact).Post("/settings/users/"+itoa(contact.ID)+"/impersonation", form).AssertForbidden()
	c.AssertDatabaseCount("impersonations", 0)
}

func TestStaffWithTheWriteGrantActAsTheContactButCantPayOrSign(t *testing.T) {
	c := tests.New(t)
	staff := tests.StaffWith(c, access.ImpersonateWrite, "clients.view")
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	signIn(c, staff)
	viewAs(c, contact)

	c.Put("/impersonation", url.Values{}).AssertInvalid("reason")
	c.From("/portal").Put("/impersonation", url.Values{"reason": {"They asked us to open a ticket for them"}}).AssertRedirect("/portal")
	c.AssertDatabaseHas("impersonations", db.Values{"user_id": contact.ID, "mode": "act", "act_reason": "They asked us to open a ticket for them"})

	c.Post("/portal/tickets", url.Values{"subject": {"Printer"}, "body": {"Opened for Todd"}, "priority": {"normal"}})
	if _, err := model.Query[support.Ticket]().WhereEq("client_id", client.ID).First(c.Context()); err != nil {
		t.Fatal("acting as the contact should open the ticket: ", err)
	}
	c.AssertDatabaseHas("impersonation_actions", db.Values{"method": "POST", "path": "/portal/tickets", "failed": false})

	c.From("/portal").Post("/portal/proposals/1/accept", nil).AssertInvalid("impersonation")
	c.From("/portal").Post("/portal/invoices/1/pay", nil).AssertInvalid("impersonation")
	c.Get("/settings/profile").AssertForbidden()
	c.AssertDatabaseCount("impersonation_actions", 1)

	// Signing out ends the view without touching the contact's sign-in elsewhere.
	c.Post("/logout", nil).AssertRedirect("/clients/" + itoa(client.ID)).AssertAuthenticatedAs(staff)
	c.AssertDatabaseHas("impersonations", db.Values{"user_id": contact.ID, "ended_by": impersonation.SignedOut})
	if after := reload(t, c, contact.ID); after.RememberToken != contact.RememberToken {
		t.Error("ending the view shouldn't sign the contact out of their own devices")
	}
}

func TestViewOnlyStaffCantSwitchToActing(t *testing.T) {
	c := tests.New(t)
	staff := tests.StaffWith(c, access.Impersonate, "clients.view")
	contact := tests.ContactOf(c, tests.Client(c))
	signIn(c, staff)
	viewAs(c, contact)

	c.Put("/impersonation", url.Values{"reason": {"Just because"}}).AssertForbidden()
	c.AssertDatabaseHas("impersonations", db.Values{"user_id": contact.ID, "mode": "view"})
}

func TestAViewEndsAfterAnHour(t *testing.T) {
	c := tests.New(t).Freeze()
	staff := tests.StaffWith(c, access.Impersonate, "clients.view")
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	signIn(c, staff)
	viewAs(c, contact)

	c.Travel(59 * time.Minute)
	c.Get("/portal").AssertOK().AssertAuthenticatedAs(contact)
	c.Travel(2 * time.Minute)
	c.Get("/portal").AssertRedirect("/clients/" + itoa(client.ID)).AssertAuthenticatedAs(staff)
	c.AssertDatabaseHas("impersonations", db.Values{"user_id": contact.ID, "ended_by": impersonation.TimedOut})
}

func TestAContactsRequiredTwoFactorDoesntStopStaffViewingAsThem(t *testing.T) {
	c := tests.New(t)
	staff := tests.StaffWith(c, access.Impersonate, "clients.view")
	client := tests.Client(c)
	role := models.Role{Name: "Portal", RequiresTwoFactor: true}
	if err := model.Create(c.Context(), &role); err != nil {
		t.Fatal(err)
	}
	contact := tests.ContactOf(c, client)
	if _, err := db.Table("users").WhereEq("id", contact.ID).Update(c.Context(), db.Values{"role_id": role.ID}); err != nil {
		t.Fatal(err)
	}
	signIn(c, staff)
	viewAs(c, contact)

	c.Get("/portal").AssertOK()
}

func TestOwnersSeeEveryPortalViewInSettingsAndOverMCP(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	signIn(c, owner)
	viewAs(c, contact)
	c.Delete("/impersonation")

	rows := c.Get("/settings/impersonations").AssertOK().Prop[[]map[string]any]("impersonations")
	if len(rows) != 1 || rows[0]["reason"] != "Checking the invoice they asked about" {
		t.Errorf("the log lists %v", rows)
	}

	registry := core.RegistryFrom(c.Context())
	call := func(user *models.User, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(c.Context(), user, "impersonations_list", tools.Invocation{Arguments: jsontext.Value(encoded)})
	}
	result, err := call(owner, map[string]any{"client_id": client.ID})
	if err != nil {
		t.Fatal(err)
	}
	if listed := result.(map[string]any)["impersonations"].([]impersonation.Row); len(listed) != 1 || listed[0].UserID != contact.ID {
		t.Errorf("the tool lists %v", listed)
	}
	if _, err := call(tests.StaffWith(c, "clients.view"), map[string]any{}); err == nil {
		t.Error("staff who can't manage users shouldn't read the log")
	}
}
