package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	lmail "go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/mails"
	"tradehall/tests"
)

func contactPath(client *models.Client) string {
	return "/clients/" + itoa(client.ID) + "/contacts"
}

func TestStaffAddSeveralContactsToAClientWithoutPortalLogins(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	path := "/clients/" + itoa(client.ID)

	c.ActingAs(owner).From(path).PostJSON(contactPath(client), map[string]any{
		"name": "Todd Baker", "title": "Owner", "email": "Todd@TCB.test", "phone": "616-555-0100",
		"notes": "Prefers texts", "is_primary": true,
	}).AssertRedirect(path)
	c.ActingAs(owner).From(path).PostJSON(contactPath(client), map[string]any{
		"name": "Amy Ruiz", "title": "Office manager", "email": "amy@tcb.test", "is_billing": true,
	}).AssertRedirect(path)
	c.ActingAs(owner).From(path).PostJSON(contactPath(client), map[string]any{"name": "Sam on the floor"}).AssertRedirect(path)

	c.AssertDatabaseCount("client_contacts", 3)
	c.AssertDatabaseHas("client_contacts", db.Values{"name": "Todd Baker", "email": "todd@tcb.test", "is_primary": true, "user_id": nil})
	c.AssertDatabaseCount("users", 1)
	mail.AssertNothingSent()

	contacts := c.ActingAs(owner).Get(path).AssertOK().Prop[[]map[string]any]("contacts")
	if len(contacts) != 3 || contacts[0]["name"] != "Todd Baker" || contacts[0]["portal"] != "off" {
		t.Errorf("the client page lists %v", contacts)
	}

	c.ActingAs(owner).Get("/search?q=amy").AssertJSONPath("results.0.kind", "Contact").
		AssertJSONPath("results.0.href", path)
}

func TestOnlyOneContactIsPrimary(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	for _, name := range []string{"First", "Second"} {
		c.ActingAs(owner).PostJSON(contactPath(client), map[string]any{"name": name, "is_primary": true})
	}

	c.AssertDatabaseHas("client_contacts", db.Values{"name": "First", "is_primary": false})
	c.AssertDatabaseHas("client_contacts", db.Values{"name": "Second", "is_primary": true})
}

func TestTurningOnPortalAccessInvitesTheContact(t *testing.T) {
	c := tests.New(t)
	mail := mailtest.New(c)
	owner := tests.Owner(c)
	client := tests.Client(c)

	c.ActingAs(owner).From("/clients").PostJSON(contactPath(client), map[string]any{"name": "No email", "portal": true}).
		AssertInvalid("email")

	c.ActingAs(owner).PostJSON(contactPath(client), map[string]any{"name": "Amy Ruiz", "email": "amy@tcb.test"})
	contact, err := model.Query[models.ClientContact]().WhereEq("email", "amy@tcb.test").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(owner).PutJSON(contactPath(client)+"/"+itoa(contact.ID), map[string]any{
		"name": "Amy Ruiz", "email": "amy@tcb.test", "portal": true,
	})

	account, err := model.Query[models.User]().WhereEq("email", "amy@tcb.test").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !account.BelongsToClient(client.ID) {
		t.Errorf("the portal account belongs to client %v", account.ClientID)
	}
	c.AssertDatabaseHas("client_contacts", db.Values{"id": contact.ID, "user_id": account.ID})
	mail.AssertQueued(func(m mails.Invitation, _ lmail.QueuedEmail) bool { return m.Name == "Amy Ruiz" })

	contacts := c.ActingAs(owner).Get("/clients/" + itoa(client.ID)).Prop[[]map[string]any]("contacts")
	if contacts[0]["portal"] != "invited" {
		t.Errorf("an invited contact shows portal %v", contacts[0]["portal"])
	}

	c.ActingAs(owner).PutJSON(contactPath(client)+"/"+itoa(contact.ID), map[string]any{
		"name": "Amy R.", "email": "amy@tcb.test", "portal": false,
	})
	account, err = model.Find[models.User](c.Context(), account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if account.IsActive() || account.Name != "Amy R." {
		t.Errorf("after turning portal access off the account is %+v", account)
	}

	c.ActingAs(owner).PostJSON(contactPath(client)+"/"+itoa(contact.ID)+"/invitation", nil)
	mail.AssertQueuedTimes[mails.Invitation](1)

	c.ActingAs(owner).PutJSON(contactPath(client)+"/"+itoa(contact.ID), map[string]any{
		"name": "Amy R.", "email": "amy@tcb.test", "portal": true,
	})
	mail.AssertQueuedTimes[mails.Invitation](2)
	c.AssertDatabaseCount("users", 2)
}

func TestAPortalLoginCantTakeAnotherAccountsEmail(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	c.ActingAs(owner).From("/clients").PostJSON(contactPath(client), map[string]any{
		"name": "Imposter", "email": owner.Email, "portal": true,
	}).AssertInvalid("email")
	c.AssertDatabaseCount("client_contacts", 0)
}

func TestStaffWithoutUserManagementCantGrantPortalAccess(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	manager := tests.StaffWith(c, "clients.view", "clients.manage")

	c.ActingAs(manager).PostJSON(contactPath(client), map[string]any{"name": "Amy", "email": "amy@tcb.test", "portal": true}).
		AssertForbidden()
	c.ActingAs(manager).PostJSON(contactPath(client), map[string]any{"name": "Amy", "email": "amy@tcb.test"})
	c.AssertDatabaseCount("client_contacts", 1)

	viewer := tests.StaffWith(c, "clients.view")
	c.ActingAs(viewer).PostJSON(contactPath(client), map[string]any{"name": "Nope"}).AssertForbidden()
	c.ActingAs(tests.ContactOf(c, client)).PostJSON(contactPath(client), map[string]any{"name": "Nope"}).AssertForbidden()
}

func TestRemovingAContactTurnsOffTheirLogin(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	other := tests.Client(c)

	c.ActingAs(owner).PostJSON(contactPath(client), map[string]any{"name": "Amy", "email": "amy@tcb.test", "portal": true})
	contact, err := model.Query[models.ClientContact]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).DeleteJSON(contactPath(other) + "/" + itoa(contact.ID)).AssertNotFound()
	c.ActingAs(owner).DeleteJSON(contactPath(client) + "/" + itoa(contact.ID))

	c.AssertDatabaseCount("client_contacts", 0)
	account, err := model.Find[models.User](c.Context(), *contact.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if account.IsActive() {
		t.Error("a removed contact can still sign in")
	}
}

func TestPortalUsersAddedInSettingsAppearAsContacts(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	c.ActingAs(owner).Post("/settings/users", url.Values{
		"name": {"Nia"}, "email": {"nia@tcb.test"}, "kind": {"contact"}, "client_id": {itoa(client.ID)},
	})

	account, err := model.Query[models.User]().WhereEq("email", "nia@tcb.test").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("client_contacts", db.Values{"client_id": client.ID, "user_id": account.ID, "name": "Nia"})
}

func TestBillingEmailsGoToBillingContactsThenTheParents(t *testing.T) {
	c := tests.New(t)
	parent := tests.Client(c)
	brand := tests.Client(c)
	must(t, model.Update(c.Context(), brand, db.Values{"parent_id": parent.ID}))

	email := func(address string) *string { return &address }
	addresses := func(clientID int64, billing bool) []string {
		t.Helper()
		var recipients []lmail.Recipient
		var err error
		if billing {
			recipients, err = models.BillingRecipients(c.Context(), clientID)
		} else {
			recipients, err = models.Recipients(c.Context(), clientID)
		}
		must(t, err)
		found := []string{}
		for _, recipient := range recipients {
			found = append(found, recipient.MailAddress().Email)
		}
		return found
	}

	if got := addresses(brand.ID, true); len(got) != 1 || got[0] != *brand.Email {
		t.Errorf("with no contacts, billing goes to %v", got)
	}

	must(t, model.Create(c.Context(), &models.ClientContact{ClientID: parent.ID, Name: "Todd", Email: email("todd@craft.test"), IsBilling: true}))
	if got := addresses(brand.ID, true); len(got) != 1 || got[0] != "todd@craft.test" {
		t.Errorf("a sub-brand with no billing contact bills %v", got)
	}

	must(t, model.Create(c.Context(), &models.ClientContact{ClientID: brand.ID, Name: "Amy", Email: email("amy@tcb.test"), IsBilling: true}))
	must(t, model.Create(c.Context(), &models.ClientContact{ClientID: brand.ID, Name: "Pat", Email: email("pat@tcb.test"), IsPrimary: true}))
	if got := addresses(brand.ID, true); len(got) != 1 || got[0] != "amy@tcb.test" {
		t.Errorf("a sub-brand's own billing contact should win, got %v", got)
	}
	if got := addresses(brand.ID, false); len(got) != 1 || got[0] != "pat@tcb.test" {
		t.Errorf("with no portal logins, other email goes to %v", got)
	}

	portal := tests.ContactOf(c, brand)
	if got := addresses(brand.ID, false); len(got) != 1 || got[0] != portal.Email {
		t.Errorf("with a portal login, other email goes to %v", got)
	}
}

func TestClientsNestSubBrandsOneLevelDeep(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	craft := tests.Client(c)
	other := tests.Client(c)

	c.ActingAs(owner).PostJSON("/clients", map[string]any{"name": "TCB", "parent_id": craft.ID})
	tcb, err := model.Query[models.Client]().WhereEq("name", "TCB").First(c.Context())
	must(t, err)
	if tcb.ParentID == nil || *tcb.ParentID != craft.ID {
		t.Fatalf("TCB's parent is %v", tcb.ParentID)
	}

	c.ActingAs(owner).From("/clients/create").PostJSON("/clients", map[string]any{"name": "Deep", "parent_id": tcb.ID}).
		AssertInvalid("parent_id")
	c.ActingAs(owner).From("/clients/"+itoa(craft.ID)+"/edit").PutJSON("/clients/"+itoa(craft.ID), map[string]any{
		"name": craft.Name, "parent_id": other.ID,
	}).AssertInvalid("parent_id")
	c.ActingAs(owner).From("/clients/"+itoa(other.ID)+"/edit").PutJSON("/clients/"+itoa(other.ID), map[string]any{
		"name": other.Name, "parent_id": other.ID,
	}).AssertInvalid("parent_id")

	c.ActingAs(owner).PostJSON(contactPath(craft), map[string]any{"name": "Todd", "title": "Owner"})
	page := c.ActingAs(owner).Get("/clients/" + itoa(tcb.ID)).AssertOK()
	if parent := page.Prop[map[string]any]("parent"); parent["name"] != craft.Name {
		t.Errorf("TCB's page names parent %v", parent)
	}
	if shared := page.Prop[[]map[string]any]("shared_contacts"); len(shared) != 1 || shared[0]["name"] != "Todd" {
		t.Errorf("TCB's page shares %v", shared)
	}
	if brands := c.ActingAs(owner).Get("/clients/" + itoa(craft.ID)).Prop[[]map[string]any]("sub_brands"); len(brands) != 1 {
		t.Errorf("Craft lists sub-brands %v", brands)
	}

	c.ActingAs(owner).Get("/clients/" + itoa(tcb.ID) + "/edit").AssertOK().AssertInertia("Clients/Edit")
	c.ActingAs(owner).PutJSON("/clients/"+itoa(tcb.ID), map[string]any{"name": "TCB Bakery", "phone": "616-555-0101"}).
		AssertRedirect("/clients/" + itoa(tcb.ID))
	c.AssertDatabaseHas("clients", db.Values{"id": tcb.ID, "name": "TCB Bakery", "parent_id": nil})
	c.ActingAs(tests.StaffWith(c, "clients.view")).PutJSON("/clients/"+itoa(tcb.ID), map[string]any{"name": "X"}).AssertForbidden()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
