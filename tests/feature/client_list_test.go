package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/tests"
)

func clientNames(rows []map[string]any) []string {
	names := []string{}
	for _, row := range rows {
		names = append(names, row["name"].(string))
	}

	return names
}

func TestClientsListSearchesFiltersSortsAndPages(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	for _, name := range []string{"Birch Bakery", "alder Accounting", "Cedar Cafe"} {
		client := models.Client{Name: name}
		if err := model.Create(c.Context(), &client); err != nil {
			t.Fatal(err)
		}
	}
	cedar, err := model.Query[models.Client]().WhereEq("name", "Cedar Cafe").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	shop := models.Client{Name: "Cedar Cafe Downtown", ParentID: &cedar.ID}
	if err := model.Create(c.Context(), &shop); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(owner).PostJSON(contactPath(&cedar), map[string]any{"name": "Pat Rowe", "email": "pat@cedar.test", "is_primary": true})

	res := c.ActingAs(owner).Get("/clients").AssertOK()
	if got := clientNames(res.Prop[[]map[string]any]("clients")); !slices.Equal(got, []string{"alder Accounting", "Birch Bakery", "Cedar Cafe", "Cedar Cafe Downtown"}) {
		t.Errorf("default order is by name, case-insensitive: %v", got)
	}
	rows := res.Prop[[]map[string]any]("clients")
	if contact := rows[2]["contact"].(map[string]any); contact["name"] != "Pat Rowe" || rows[2]["sub_brands"] != float64(1) {
		t.Errorf("Cedar Cafe's row is %v", rows[2])
	}
	if rows[3]["parent_name"] != "Cedar Cafe" {
		t.Errorf("the sub-brand's row is %v", rows[3])
	}

	got := clientNames(c.ActingAs(owner).Get("/clients?sort=name&direction=desc").Prop[[]map[string]any]("clients"))
	if !slices.Equal(got, []string{"Cedar Cafe Downtown", "Cedar Cafe", "Birch Bakery", "alder Accounting"}) {
		t.Errorf("sorted Z to A: %v", got)
	}

	got = clientNames(c.ActingAs(owner).Get("/clients?q=pat%40cedar").Prop[[]map[string]any]("clients"))
	if !slices.Equal(got, []string{"Cedar Cafe"}) {
		t.Errorf("searching a contact's email finds %v", got)
	}

	got = clientNames(c.ActingAs(owner).Get("/clients?kind=sub_brand").Prop[[]map[string]any]("clients"))
	if !slices.Equal(got, []string{"Cedar Cafe Downtown"}) {
		t.Errorf("the sub-brands filter shows %v", got)
	}

	got = clientNames(c.ActingAs(owner).Get("/clients?kind=nonsense&sort=password").Prop[[]map[string]any]("clients"))
	if len(got) != 4 {
		t.Errorf("unknown filter values and sorts are ignored, got %v", got)
	}

	list := c.ActingAs(owner).Get("/clients").Prop[map[string]any]("list")
	if list["total"] != float64(4) || list["sort"] != "name" || list["filters"].(map[string]any)["status"] != "active" {
		t.Errorf("the list state is %v", list)
	}
}

func TestArchivingAClientHidesItAndItsSubBrands(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	parent := tests.Client(c)
	child := models.Client{Name: "Downtown shop", ParentID: &parent.ID}
	if err := model.Create(c.Context(), &child); err != nil {
		t.Fatal(err)
	}
	other := tests.Client(c)
	path := "/clients/" + itoa(parent.ID)

	c.ActingAs(owner).From(path).Post(path+"/archive", nil).AssertRedirect(path)

	c.AssertDatabaseMissing("clients", db.Values{"id": parent.ID, "archived_at": nil})
	c.AssertDatabaseMissing("clients", db.Values{"id": child.ID, "archived_at": nil})
	c.AssertDatabaseHas("clients", db.Values{"id": other.ID, "archived_at": nil})
	c.AssertDatabaseHas("activities", db.Values{"client_id": parent.ID, "description": "Archived the client"})

	got := clientNames(c.ActingAs(owner).Get("/clients").Prop[[]map[string]any]("clients"))
	if !slices.Equal(got, []string{other.Name}) {
		t.Errorf("the active list shows %v", got)
	}
	res := c.ActingAs(owner).Get("/clients?status=archived")
	if got := clientNames(res.Prop[[]map[string]any]("clients")); !slices.Equal(got, []string{parent.Name, "Downtown shop"}) {
		t.Errorf("the archived list shows %v", got)
	}
	tabs := res.Prop[[]map[string]any]("list.filter_options.0.options")
	if tabs[0]["count"] != float64(1) || tabs[1]["count"] != float64(2) || tabs[2]["count"] != float64(3) {
		t.Errorf("the tab counts are %v", tabs)
	}
	if got := clientNames(c.ActingAs(owner).Get("/clients?status=").Prop[[]map[string]any]("clients")); len(got) != 3 {
		t.Errorf("All shows %v", got)
	}

	choices := c.ActingAs(owner).Get("/tickets/create").Prop[[]map[string]any]("clients")
	if len(choices) != 1 || choices[0]["id"] != float64(other.ID) {
		t.Errorf("a new ticket offers %v", choices)
	}

	c.ActingAs(owner).From(path).Delete(path + "/archive").AssertRedirect(path)
	c.AssertDatabaseHas("clients", db.Values{"id": parent.ID, "archived_at": nil})
	c.AssertDatabaseHas("clients", db.Values{"id": child.ID, "archived_at": nil})
}

func TestRestoringKeepsSubBrandsArchivedOnTheirOwn(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	parent := tests.Client(c)
	child := models.Client{Name: "Closed shop", ParentID: &parent.ID}
	if err := model.Create(c.Context(), &child); err != nil {
		t.Fatal(err)
	}

	if _, err := callTool(c, owner, "clients_archive", map[string]any{"client_id": child.ID}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("clients", db.Values{"id": parent.ID, "archived_at": nil})
	// Archived a second later, so the parent's archive time differs from the shop's.
	if _, err := db.Table("clients").WhereEq("id", child.ID).Update(c.Context(), db.Values{"archived_at": "2026-01-01 00:00:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(c, owner, "clients_archive", map[string]any{"client_id": parent.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(c, owner, "clients_restore", map[string]any{"client_id": parent.ID}); err != nil {
		t.Fatal(err)
	}

	c.AssertDatabaseHas("clients", db.Values{"id": parent.ID, "archived_at": nil})
	c.AssertDatabaseMissing("clients", db.Values{"id": child.ID, "archived_at": nil})

	found, err := callTool(c, owner, "clients_search", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if clients := found.(map[string]any)["clients"]; len(clients.([]map[string]any)) != 1 {
		t.Errorf("clients_search finds %v", clients)
	}
}

func TestOnlyStaffWhoManageClientsCanArchive(t *testing.T) {
	c := tests.New(t)
	viewer := tests.StaffWith(c, "clients.view")
	client := tests.Client(c)

	c.ActingAs(viewer).Post("/clients/"+itoa(client.ID)+"/archive", nil).AssertForbidden()
	c.AssertDatabaseHas("clients", db.Values{"id": client.ID, "archived_at": nil})
	if _, err := callTool(c, viewer, "clients_archive", map[string]any{"client_id": client.ID}); err == nil {
		t.Error("a viewer archived a client with the tool")
	}
}
