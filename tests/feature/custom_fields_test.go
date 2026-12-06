package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/fields"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/automations"
	"tradehall/tests"
)

// defineField adds a custom field through the settings page, as an owner.
func defineField(t *testing.T, c *laraveltest.Client, entity string, values map[string]any) fields.Field {
	t.Helper()

	values["entity"] = entity
	c.ActingAs(tests.Owner(c)).PostJSON("/settings/custom-fields", values).
		AssertRedirect("/settings/custom-fields?entity=" + entity)

	field, err := model.Query[fields.Field]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return field
}

func leadFields(t *testing.T, c *laraveltest.Client) (fields.Field, fields.Field) {
	t.Helper()

	stage := defineField(t, c, "client", map[string]any{
		"label": "Lead stage", "type": "select", "options": []string{"New", "Qualified", "Won"},
		"required": true, "show_in_list": true,
	})
	source := defineField(t, c, "client", map[string]any{"label": "Referral source", "type": "text", "visible_to_client": true})

	return stage, source
}

func valuesOf(t *testing.T, c *laraveltest.Client, entity string, id int64) fields.Values {
	t.Helper()

	values, err := fields.Load(c.Context(), entity, id)
	if err != nil {
		t.Fatal(err)
	}

	return values[id]
}

func TestTheOwnerDefinesCustomFieldsInSettings(t *testing.T) {
	c := tests.New(t)
	stage, _ := leadFields(t, c)

	if stage.Key != "lead_stage" || stage.Type != fields.Select || len(stage.Options.V) != 3 || !stage.Required {
		t.Errorf("stage field: %+v", stage)
	}
	tests.Page(c.ActingAs(tests.Owner(c)).Get("/settings/custom-fields"), "Settings/CustomFields").AssertOK()

	c.ActingAs(tests.Owner(c)).PostJSON("/settings/custom-fields", map[string]any{
		"entity": "client", "label": "Tier", "type": "select",
	}).AssertInvalid("options")
	c.ActingAs(tests.Owner(c)).PostJSON("/settings/custom-fields", map[string]any{
		"entity": "client", "label": "Lead stage", "type": "text",
	}).AssertInvalid("key")
	c.ActingAs(tests.Owner(c)).PostJSON("/settings/custom-fields", map[string]any{
		"entity": "spaceship", "label": "Fuel", "type": "text",
	}).AssertInvalid("entity")

	c.ActingAs(tests.Owner(c)).PutJSON(fmt.Sprintf("/settings/custom-fields/%d", stage.ID), map[string]any{
		"label": "Stage", "type": "text",
	}).AssertInvalid("type")
	c.ActingAs(tests.Owner(c)).PutJSON(fmt.Sprintf("/settings/custom-fields/%d", stage.ID), map[string]any{
		"label": "Stage", "type": "select", "options": []string{"New", "Lost"}, "show_in_list": true,
	}).AssertRedirect("/settings/custom-fields?entity=client")
	c.AssertDatabaseHas("custom_fields", db.Values{"id": stage.ID, "label": "Stage", "key": "lead_stage", "required": false})

	staff := tests.StaffWith(c, "clients.manage")
	c.ActingAs(staff).Get("/settings/custom-fields").AssertForbidden()
	c.ActingAs(staff).PostJSON("/settings/custom-fields", map[string]any{"entity": "client", "label": "X", "type": "text"}).AssertForbidden()
}

func TestStaffFillCustomFieldsWhenAddingAClient(t *testing.T) {
	c := tests.New(t)
	leadFields(t, c)
	owner := tests.Owner(c)

	c.ActingAs(owner).PostJSON("/clients", map[string]any{"name": "Lakeshore Insurance"}).AssertInvalid("custom_fields.lead_stage")
	c.ActingAs(owner).PostJSON("/clients", map[string]any{
		"name": "Lakeshore Insurance", "custom_fields": map[string]any{"lead_stage": "Maybe"},
	}).AssertInvalid("custom_fields.lead_stage")
	c.AssertDatabaseCount("clients", 0)

	c.ActingAs(owner).PostJSON("/clients", map[string]any{
		"name":          "Lakeshore Insurance",
		"custom_fields": map[string]any{"lead_stage": "Qualified", "referral_source": "Chamber of commerce"},
	}).AssertRedirectContains("/clients/")

	client, err := model.Query[models.Client]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	values := valuesOf(t, c, "client", client.ID)
	if values["lead_stage"] != "Qualified" || values["referral_source"] != "Chamber of commerce" {
		t.Errorf("values: %v", values)
	}

	panel := tests.Page(c.ActingAs(owner).Get(fmt.Sprintf("/clients/%d", client.ID)), "Clients/Show").
		Prop[map[string]any]("custom_fields")
	if panel["can_edit"] != true || len(panel["fields"].([]any)) != 2 {
		t.Errorf("panel: %v", panel)
	}
}

func TestThePanelSavesARecordsFieldsAndAnnouncesTheChange(t *testing.T) {
	c := tests.New(t)
	leadFields(t, c)
	owner := tests.Owner(c)
	client := tests.Client(c)
	automation := automationOn(t, c, "core.custom_fields_changed", `export default function (event, tradehall) {
  tradehall.log(event.entity, event.changes.lead_stage.from, event.changes.lead_stage.to, event.client.custom_fields.referral_source);
}`, nil)
	path := fmt.Sprintf("/custom-fields/client/%d", client.ID)

	c.ActingAs(owner).From("/").PutJSON(path, map[string]any{"custom_fields": map[string]any{}}).
		AssertInvalid("custom_fields.lead_stage")
	c.ActingAs(owner).From("/").PutJSON(path, map[string]any{
		"custom_fields": map[string]any{"lead_stage": "Won", "referral_source": "Rotary"},
	}).AssertRedirect("/")

	runs := runsOf(t, c, automation)
	if len(runs) != 1 || runs[0].Status != automations.Succeeded {
		t.Fatalf("runs: %+v", runs)
	}
	if logs := strings.Join(runs[0].Logs.V, "\n"); logs != "client null Won Rotary" {
		t.Errorf("the script saw %q", logs)
	}

	// Saving the same values again changes nothing, so nothing is announced.
	c.ActingAs(owner).From("/").PutJSON(path, map[string]any{
		"custom_fields": map[string]any{"lead_stage": "Won", "referral_source": "Rotary"},
	}).AssertRedirect("/")
	if runs := runsOf(t, c, automation); len(runs) != 1 {
		t.Errorf("an unchanged save ran the automation again: %d runs", len(runs))
	}

	viewer := tests.StaffWith(c, "clients.view")
	c.ActingAs(viewer).PutJSON(path, map[string]any{"custom_fields": map[string]any{"lead_stage": "New"}}).AssertForbidden()
	c.ActingAs(tests.ContactOf(c, client)).PutJSON(path, map[string]any{"custom_fields": map[string]any{"lead_stage": "New"}}).AssertForbidden()
	c.ActingAs(owner).PutJSON("/custom-fields/spaceship/1", map[string]any{}).AssertNotFound()
	c.ActingAs(owner).PutJSON("/custom-fields/client/999999", map[string]any{}).AssertNotFound()
}

func TestTheClientListFiltersAndSortsByCustomFields(t *testing.T) {
	c := tests.New(t)
	leadFields(t, c)
	owner := tests.Owner(c)
	for name, stage := range map[string]string{"Anchor Dental": "Won", "Beacon Realty": "New", "Cove Bakery": "Qualified"} {
		c.ActingAs(owner).PostJSON("/clients", map[string]any{"name": name, "custom_fields": map[string]any{"lead_stage": stage}}).
			AssertRedirectContains("/clients/")
	}

	names := func(path string) []string {
		found := []string{}
		for _, client := range c.ActingAs(owner).Get(path).Prop[[]map[string]any]("clients") {
			found = append(found, client["name"].(string))
		}
		return found
	}

	if got := names("/clients?field[lead_stage]=Won"); len(got) != 1 || got[0] != "Anchor Dental" {
		t.Errorf("filtered: %v", got)
	}
	if got := strings.Join(names("/clients?sort=field.lead_stage&direction=desc"), ", "); got != "Anchor Dental, Cove Bakery, Beacon Realty" {
		t.Errorf("sorted: %s", got)
	}

	res := c.ActingAs(owner).Get("/clients/export?field[lead_stage]=Qualified").AssertOK()
	body := res.Body
	if !strings.Contains(body, "Lead stage,Referral source") || !strings.Contains(body, "Cove Bakery") || strings.Contains(body, "Anchor Dental") {
		t.Errorf("export:\n%s", body)
	}
	c.ActingAs(tests.StaffWith(c)).Get("/clients/export").AssertForbidden()
}

func TestContactsSeeOnlyFieldsMarkedForClients(t *testing.T) {
	c := tests.New(t)
	leadFields(t, c)
	client := tests.Client(c)
	if err := fields.Save(c.Context(), "client", client.ID, fields.Values{"lead_stage": "Won", "referral_source": "Rotary"}); err != nil {
		t.Fatal(err)
	}

	panel := c.ActingAs(tests.ContactOf(c, client)).Get("/portal").Prop[map[string]any]("custom_fields")
	values := panel["values"].(map[string]any)
	if len(panel["fields"].([]any)) != 1 || values["referral_source"] != "Rotary" || values["lead_stage"] != nil {
		t.Errorf("the portal shows %v", panel)
	}
}

func TestAgentsReadAndSetCustomFieldsThroughTools(t *testing.T) {
	c := tests.New(t)
	leadFields(t, c)
	client := tests.Client(c)
	registry := core.RegistryFrom(c.Context())
	call := func(user *models.User, name string, arguments map[string]any) (any, error) {
		encoded, err := json.Marshal(arguments)
		if err != nil {
			t.Fatal(err)
		}
		return registry.Call(c.Context(), user, name, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}

	manager := tests.StaffWith(c, "clients.view", "clients.manage")
	if _, err := call(manager, "custom_fields_set", map[string]any{
		"record_type": "client", "record_id": client.ID, "values": map[string]any{"lead_stage": "Nope"},
	}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("an invalid choice: %v", err)
	}
	if _, err := call(manager, "custom_fields_set", map[string]any{
		"record_type": "client", "record_id": client.ID, "values": map[string]any{"lead_stage": "Qualified"},
	}); err != nil {
		t.Fatal(err)
	}
	if values := valuesOf(t, c, "client", client.ID); values["lead_stage"] != "Qualified" {
		t.Errorf("values: %v", values)
	}

	found, err := call(manager, "clients_search", map[string]any{"custom_fields": map[string]any{"lead_stage": "Qualified"}})
	if err != nil {
		t.Fatal(err)
	}
	if clients := found.(map[string]any)["clients"].([]map[string]any); len(clients) != 1 || clients[0]["id"] != client.ID {
		t.Errorf("search found %v", clients)
	}

	viewer := tests.StaffWith(c, "clients.view")
	if _, err := call(viewer, "custom_fields_set", map[string]any{
		"record_type": "client", "record_id": client.ID, "values": map[string]any{"lead_stage": "Won"},
	}); tools.KindOf(err) != tools.KindDenied {
		t.Errorf("a viewer set a field: %v", err)
	}
	if _, err := call(viewer, "custom_fields_get", map[string]any{"record_type": "client", "record_id": 999999}); tools.KindOf(err) != tools.KindNotFound {
		t.Errorf("a missing record: %v", err)
	}
	if _, err := call(viewer, "clients_create", map[string]any{"name": "No stage"}); err == nil {
		t.Errorf("a client was added without its required field")
	}
}

func TestModulesRecordsTakeCustomFields(t *testing.T) {
	c := tests.New(t)
	site := defineField(t, c, "ticket", map[string]any{"label": "Site", "type": "select", "options": []string{"Main office", "Warehouse"}, "visible_to_client": true})
	_, contact, ticket := openTicket(t, c)
	manager := tests.StaffWith(c, "support.tickets.view", "support.tickets.manage")

	c.ActingAs(manager).From("/").PutJSON(fmt.Sprintf("/custom-fields/ticket/%d", ticket.ID), map[string]any{
		"custom_fields": map[string]any{site.Key: "Warehouse"},
	}).AssertRedirect("/")

	panel := tests.Page(c.ActingAs(manager).Get(fmt.Sprintf("/tickets/%d", ticket.ID)), "Support/Show").Prop[map[string]any]("custom_fields")
	if panel["values"].(map[string]any)["site"] != "Warehouse" {
		t.Errorf("the ticket panel shows %v", panel)
	}
	list := c.ActingAs(manager).Get("/tickets?field[site]=Main+office").Prop[[]any]("tickets")
	if len(list) != 0 {
		t.Errorf("the filter kept %d tickets", len(list))
	}
	portal := c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d", ticket.ID)).Prop[map[string]any]("custom_fields")
	if portal["values"].(map[string]any)["site"] != "Warehouse" {
		t.Errorf("the portal panel shows %v", portal)
	}

	c.ActingAs(tests.StaffWith(c, "support.tickets.view")).PutJSON(fmt.Sprintf("/custom-fields/ticket/%d", ticket.ID), map[string]any{}).
		AssertForbidden()

	c.ActingAs(tests.Owner(c)).Delete(fmt.Sprintf("/settings/custom-fields/%d", site.ID)).AssertRedirect("/settings/custom-fields?entity=ticket")
	c.AssertDatabaseCount("custom_field_values", 0)
}

// TestEveryFieldTypeFiltersAndSortsTheList covers each type's SQL, which differs between
// PostgreSQL and SQLite.
func TestEveryFieldTypeFiltersAndSortsTheList(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	defineField(t, c, "client", map[string]any{"label": "Notes", "type": "text"})
	defineField(t, c, "client", map[string]any{"label": "Services", "type": "multi_select", "options": []string{"Network", "Phones", "Cameras"}})
	defineField(t, c, "client", map[string]any{"label": "Contract", "type": "checkbox"})
	defineField(t, c, "client", map[string]any{"label": "Seats", "type": "number"})
	defineField(t, c, "client", map[string]any{"label": "Account manager", "type": "user"})
	alex := tests.StaffWith(c)
	model.Query[models.User]().WhereEq("id", alex.ID).Update(c.Context(), db.Values{"name": "Alex"})
	zoe := tests.StaffWith(c)
	model.Query[models.User]().WhereEq("id", zoe.ID).Update(c.Context(), db.Values{"name": "Zoe"})

	clients := []struct {
		name   string
		values map[string]any
	}{
		{"Anchor Dental", map[string]any{"notes": "Uses 100% Wi-Fi", "services": []string{"Network", "Phones"}, "contract": true, "seats": 9, "account_manager": zoe.ID}},
		{"Beacon Realty", map[string]any{"notes": "wants new PHONES", "services": []string{"Phones"}, "contract": false, "seats": 12, "account_manager": alex.ID}},
		{"Cove Bakery", map[string]any{"services": []string{"Cameras"}, "seats": 100}},
	}
	for _, client := range clients {
		c.ActingAs(owner).PostJSON("/clients", map[string]any{"name": client.name, "custom_fields": client.values}).
			AssertRedirectContains("/clients/")
	}

	names := func(path string) string {
		found := []string{}
		for _, client := range c.ActingAs(owner).Get(path).Prop[[]map[string]any]("clients") {
			found = append(found, client["name"].(string))
		}
		return strings.Join(found, ", ")
	}

	for path, want := range map[string]string{
		"/clients?field[notes]=phones":                                    "Beacon Realty",
		"/clients?field[notes]=100%25":                                    "Anchor Dental",
		"/clients?field[notes]=_":                                         "",
		"/clients?field[services]=Phones":                                 "Anchor Dental, Beacon Realty",
		"/clients?field[services]=Cameras":                                "Cove Bakery",
		"/clients?field[contract]=1":                                      "Anchor Dental",
		"/clients?field[contract]=0":                                      "Beacon Realty, Cove Bakery",
		fmt.Sprintf("/clients?field[account_manager]=%d", alex.ID):        "Beacon Realty",
		"/clients?sort=field.seats":                                       "Anchor Dental, Beacon Realty, Cove Bakery",
		"/clients?sort=field.seats&direction=desc":                        "Cove Bakery, Beacon Realty, Anchor Dental",
		"/clients?sort=field.account_manager":                             "Beacon Realty, Anchor Dental, Cove Bakery",
		"/clients?sort=field.account_manager&direction=desc":              "Anchor Dental, Beacon Realty, Cove Bakery",
		"/clients?field[services]=Phones&sort=field.notes&direction=desc": "Beacon Realty, Anchor Dental",
	} {
		if got := names(path); got != want {
			t.Errorf("%s lists %q, want %q", path, got, want)
		}
	}
}
