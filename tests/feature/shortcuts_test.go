package feature_test

import (
	"slices"
	"testing"

	"tradehall/tests"
)

func TestUsersKeepTheirOwnKeyboardShortcuts(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	other := tests.StaffWith(c, "clients.view")

	c.ActingAs(owner).Get("/settings/shortcuts").AssertOK()
	c.ActingAs(owner).From("/settings/shortcuts").PutJSON("/settings/shortcuts", map[string]any{
		"bindings": map[string]string{"go:/invoices": "g v", "palette": "mod+p", "help": "off"},
		"disabled": true,
	}).AssertRedirect("/settings/shortcuts")

	saved := c.ActingAs(owner).Get("/").Prop[map[string]any]("shortcuts")
	bindings, _ := saved["bindings"].(map[string]any)
	if bindings["go:/invoices"] != "g v" || bindings["palette"] != "mod+p" || bindings["help"] != "off" || saved["disabled"] != true {
		t.Errorf("the owner's shortcuts are %v", saved)
	}

	theirs := c.ActingAs(other).Get("/").Prop[map[string]any]("shortcuts")
	if len(theirs["bindings"].(map[string]any)) != 0 {
		t.Errorf("another user got the owner's shortcuts: %v", theirs)
	}

	c.ActingAs(owner).From("/settings/shortcuts").Delete("/settings/shortcuts").AssertRedirect("/settings/shortcuts")
	if reset := c.ActingAs(owner).Get("/").Prop[map[string]any]("shortcuts"); len(reset["bindings"].(map[string]any)) != 0 {
		t.Errorf("resetting left %v", reset)
	}
}

func TestAShortcutMustBeKeys(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	for _, binding := range []string{"g c d", "mod+", "press the big red button", "<script>"} {
		c.ActingAs(owner).PutJSON("/settings/shortcuts", map[string]any{"bindings": map[string]string{"palette": binding}}).
			AssertInvalid("bindings")
	}
	c.ActingAs(owner).PutJSON("/settings/shortcuts", map[string]any{"bindings": map[string]string{"Not An Action!": "g c"}}).
		AssertInvalid("bindings")
}

func TestQuickActionsFollowPermissions(t *testing.T) {
	c := tests.New(t)

	keys := func(actions []map[string]any) []any {
		out := []any{}
		for _, action := range actions {
			out = append(out, action["key"])
		}

		return out
	}

	owner := keys(c.ActingAs(tests.Owner(c)).Get("/").Prop[[]map[string]any]("quick_actions"))
	for _, want := range []any{"clients.create", "invoices.create", "quotes.create", "projects.create"} {
		if !slices.Contains(owner, want) {
			t.Errorf("the owner's quick actions %v are missing %v", owner, want)
		}
	}

	if viewer := keys(c.ActingAs(tests.StaffWith(c, "clients.view", "invoices.view")).Get("/").Prop[[]map[string]any]("quick_actions")); len(viewer) != 0 {
		t.Errorf("someone who can only look got quick actions %v", viewer)
	}

	contact := tests.ContactOf(c, tests.Client(c))
	if portal := c.ActingAs(contact).Get("/portal").Prop[[]map[string]any]("quick_actions"); len(portal) != 0 {
		t.Errorf("a client got quick actions %v", portal)
	}
}
