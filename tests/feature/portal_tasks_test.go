package feature_test

import (
	"fmt"
	"slices"
	"testing"

	"tradehall/tests"
)

func TestThePortalHomeListsWhatIsWaitingOnTheContact(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)

	if tasks := c.ActingAs(contact).Get("/portal").Prop[[]map[string]any]("tasks"); len(tasks) != 0 {
		t.Fatalf("a contact with nothing open has tasks: %v", tasks)
	}

	invoice := issue(t, c, client)
	contract := sentContract(t, c, client)

	actions := []string{}
	for _, task := range c.ActingAs(contact).Get("/portal").Prop[[]map[string]any]("tasks") {
		actions = append(actions, fmt.Sprint(task["action"], " ", task["href"]))
	}
	slices.Sort(actions)
	want := fmt.Sprintf("[Pay /portal/invoices/%d Sign /portal/contracts/%d]", invoice.ID, contract.ID)
	if fmt.Sprint(actions) != want {
		t.Errorf("the contact's tasks are %v, want %v", actions, want)
	}

	other := tests.ContactOf(c, tests.ClientWithOffice(c))
	if tasks := c.ActingAs(other).Get("/portal").Prop[[]map[string]any]("tasks"); len(tasks) != 0 {
		t.Errorf("another client's contact sees %v", tasks)
	}
}
