package feature_test

import (
	"fmt"
	"testing"

	"tradehall/tests"
)

func TestEachPersonArrangesTheirOwnDashboard(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "clients.view")

	layout := c.ActingAs(owner).Get("/").Prop[map[string]any]("layout")
	if fmt.Sprint(layout) != "map[hidden:[] order:[]]" {
		t.Fatalf("a new dashboard's layout is %v", layout)
	}

	c.ActingAs(owner).PutJSON("/dashboard/layout", map[string]any{
		"order":  []string{"stat:Outstanding", "list:Tickets to answer"},
		"hidden": []string{"stat:Unbilled work"},
	}).AssertNoContent()

	layout = c.ActingAs(owner).Get("/").Prop[map[string]any]("layout")
	if fmt.Sprint(layout) != "map[hidden:[stat:Unbilled work] order:[stat:Outstanding list:Tickets to answer]]" {
		t.Errorf("the saved layout is %v", layout)
	}
	if theirs := c.ActingAs(tech).Get("/").Prop[map[string]any]("layout"); fmt.Sprint(theirs) != "map[hidden:[] order:[]]" {
		t.Errorf("someone else's layout changed: %v", theirs)
	}

	tooMany := make([]string, 101)
	c.ActingAs(owner).PutJSON("/dashboard/layout", map[string]any{"order": tooMany}).AssertInvalid("order")
}
