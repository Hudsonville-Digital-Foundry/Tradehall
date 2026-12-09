package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/tests"
)

// limitedToAssigned is staff whose role holds the permissions for their assigned clients only, set
// up through the Roles page.
func limitedToAssigned(t *testing.T, c *laraveltest.Client, owner *models.User, permissions ...string) *models.User {
	t.Helper()
	tech := tests.StaffWith(c)
	form := url.Values{"name": {"Tech"}}
	for _, permission := range permissions {
		form.Add("permissions[]", permission)
		form.Add("scopes[]", permission+"=assigned")
	}
	c.ActingAs(owner).Put("/settings/roles/"+itoa(*tech.RoleID), form).AssertRedirect("/settings/roles")

	return tech
}

func assign(c *laraveltest.Client, owner *models.User, client *models.Client, staff ...*models.User) {
	form := url.Values{}
	for _, person := range staff {
		form.Add("user_ids[]", itoa(person.ID))
	}
	c.ActingAs(owner).Put("/clients/"+itoa(client.ID)+"/staff", form).AssertOK()
}

func TestStaffLimitedToAssignedClientsSeeOnlyThose(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "clients.view")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	brand := models.Client{Name: "Sub-brand", ParentID: &mine.ID}
	if err := model.Create(c.Context(), &brand); err != nil {
		t.Fatal(err)
	}
	assign(c, owner, mine, tech)

	c.ActingAs(tech).Get("/clients").AssertOK().
		AssertProp("clients.0.id", float64(mine.ID)).
		AssertProp("clients.1.id", float64(brand.ID)).
		AssertPropMissing("clients.2")
	c.ActingAs(tech).Get("/clients/"+itoa(mine.ID)).AssertOK().AssertProp("staff.assigned.0.id", float64(tech.ID))
	c.ActingAs(tech).Get("/clients/" + itoa(brand.ID)).AssertOK()
	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID)).AssertNotFound()
	c.ActingAs(tech).Get("/search?q="+url.QueryEscape(theirs.Name)).AssertJSONPath("results", []any{})
	c.ActingAs(tech).Get("/").AssertOK().AssertProp("clients", float64(2))

	c.ActingAs(owner).Get("/clients").AssertProp("clients.1.id", float64(theirs.ID))
}

func TestARoleScopeIsSavedAsConditionsAndCanBeWidenedAgain(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "clients.view", "clients.manage")
	ctx := c.Context()

	rows, err := model.Query[models.RolePermission]().WhereEq("role_id", *tech.RoleID).OrderBy("permission").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Conditions == nil || access.PresetOf(rows[0].Conditions.V) != access.AssignedClients {
		t.Fatalf("the role holds %+v", rows)
	}
	c.ActingAs(owner).Get("/settings/roles/"+itoa(*tech.RoleID)+"/edit").AssertProp("scopes", map[string]any{"clients.view": "assigned", "clients.manage": "assigned"})

	c.ActingAs(owner).Put("/settings/roles/"+itoa(*tech.RoleID), url.Values{
		"name": {"Tech"}, "permissions[]": {"clients.view", "clients.manage"}, "scopes[]": {"clients.view=all"},
	}).AssertRedirect("/settings/roles")
	view, err := model.Query[models.RolePermission]().WhereEq("role_id", *tech.RoleID).WhereEq("permission", "clients.view").Get(ctx)
	if err != nil || len(view) != 1 || view[0].Conditions != nil {
		t.Errorf("clients.view should be a plain grant again, have %+v (%v)", view, err)
	}
	manage, err := model.Query[models.RolePermission]().WhereEq("role_id", *tech.RoleID).WhereEq("permission", "clients.manage").Get(ctx)
	if err != nil || len(manage) != 1 || manage[0].Conditions == nil {
		t.Errorf("clients.manage had no scope in the form, so it keeps its conditions, have %+v (%v)", manage, err)
	}

	c.ActingAs(owner).Put("/settings/roles/"+itoa(*tech.RoleID), url.Values{
		"name": {"Tech"}, "permissions[]": {"support.tickets.view"}, "scopes[]": {"support.tickets.view=assigned"},
	}).AssertInvalid("permissions")
}

func TestOnlyActiveStaffCanBeAssigned(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)

	c.ActingAs(owner).Put("/clients/"+itoa(client.ID)+"/staff", url.Values{"user_ids[]": {itoa(contact.ID)}}).AssertInvalid("user_ids")

	tech := tests.StaffWith(c)
	assign(c, owner, client, tech)
	c.AssertDatabaseHas("client_staff", db.Values{"client_id": client.ID, "user_id": tech.ID})
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "description": "Assigned " + tech.Name})
	assign(c, owner, client)
	c.AssertDatabaseMissing("client_staff", db.Values{"client_id": client.ID})
}

func TestAManagerLimitedToAssignedClientsKeepsTheClientsTheyAdd(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "clients.view", "clients.manage")
	theirs := tests.Client(c)

	c.ActingAs(tech).Post("/clients", url.Values{"name": {"New Shop"}}).AssertOK().AssertInertia("Clients/Show")
	added, err := model.Query[models.Client]().WhereEq("name", "New Shop").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("client_staff", db.Values{"client_id": added.ID, "user_id": tech.ID})
	c.ActingAs(tech).Get("/clients/" + itoa(added.ID)).AssertOK()

	c.ActingAs(tech).Get("/clients/" + itoa(theirs.ID) + "/edit").AssertNotFound()
	c.ActingAs(tech).Put("/clients/"+itoa(added.ID), url.Values{"name": {"New Shop"}, "parent_id": {itoa(theirs.ID)}}).AssertInvalid("parent_id")
	c.ActingAs(tech).Put("/clients/"+itoa(theirs.ID)+"/staff", url.Values{"user_ids[]": {itoa(tech.ID)}}).AssertNotFound()
}

func TestClientToolsFollowAssignments(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "clients.view", "clients.manage")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	registry := core.RegistryFrom(c.Context())
	call := func(user *models.User, tool string, input map[string]any) (map[string]any, error) {
		encoded, _ := json.Marshal(input)
		result, err := registry.Call(c.Context(), user, tool, tools.Invocation{Arguments: jsontext.Value(encoded)})
		if err != nil {
			return nil, err
		}
		return result.(map[string]any), nil
	}

	if _, err := call(owner, "clients_assign_staff", map[string]any{"client_id": mine.ID, "user_ids": []int64{tech.ID}}); err != nil {
		t.Fatal(err)
	}

	found, err := call(tech, "clients_search", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if listed := found["clients"].([]map[string]any); len(listed) != 1 || listed[0]["id"] != mine.ID {
		t.Errorf("clients_search found %v", listed)
	}
	if _, err := call(tech, "clients_get", map[string]any{"client_id": theirs.ID}); err == nil {
		t.Error("clients_get should not find a client they aren't assigned to")
	}
	if _, err := call(tech, "clients_update", map[string]any{"client_id": theirs.ID, "name": "Renamed"}); err == nil {
		t.Error("clients_update should not reach a client they aren't assigned to")
	}
	if _, err := call(tech, "clients_assign_staff", map[string]any{"client_id": theirs.ID, "user_ids": []int64{tech.ID}}); err == nil {
		t.Error("they can't assign themselves to a client they can't reach")
	}
	got, err := call(tech, "clients_get", map[string]any{"client_id": mine.ID})
	if err != nil {
		t.Fatal(err)
	}
	if staff := got["assigned_staff"].([]core.AssignedPerson); len(staff) != 1 || staff[0].ID != tech.ID {
		t.Errorf("clients_get lists %v as assigned", staff)
	}
}
