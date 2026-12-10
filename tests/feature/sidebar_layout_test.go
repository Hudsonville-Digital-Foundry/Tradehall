package feature_test

import (
	"fmt"
	"testing"

	"tradehall/tests"
)

func TestEachPersonArrangesTheirOwnSidebar(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "clients.view")

	empty := "map[groups:[] hidden:[] order:[]]"
	if layout := c.ActingAs(owner).Get("/").Prop[map[string]any]("sidebar_layout"); fmt.Sprint(layout) != empty {
		t.Fatalf("a new sidebar's layout is %v", layout)
	}

	c.ActingAs(owner).PutJSON("/sidebar/layout", map[string]any{
		"groups": []string{"Sales", "Work"},
		"order":  []string{"/projects", "/clients"},
		"hidden": []string{"/forms"},
	}).AssertNoContent()

	layout := c.ActingAs(owner).Get("/").Prop[map[string]any]("sidebar_layout")
	if fmt.Sprint(layout) != "map[groups:[Sales Work] hidden:[/forms] order:[/projects /clients]]" {
		t.Errorf("the saved layout is %v", layout)
	}
	if theirs := c.ActingAs(tech).Get("/").Prop[map[string]any]("sidebar_layout"); fmt.Sprint(theirs) != empty {
		t.Errorf("someone else's layout changed: %v", theirs)
	}

	c.ActingAs(owner).PutJSON("/sidebar/layout", map[string]any{"hidden": make([]string, 201)}).AssertInvalid("hidden")
}
