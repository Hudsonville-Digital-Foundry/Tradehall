package feature_test

import (
	"testing"

	"tradehall/tests"
)

func TestCheckAccessExplainsWhichGrantDecides(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := limitedToAssigned(t, c, owner, "clients.view")
	mine := tests.Client(c)
	theirs := tests.Client(c)
	assign(c, owner, mine, tech)
	page := "/settings/check-access?user_id=" + itoa(tech.ID) + "&permission=clients.view"

	c.ActingAs(owner).Get("/settings/check-access").AssertOK().AssertProp("answer", nil)
	c.ActingAs(owner).Get(page).AssertOK().
		AssertProp("answer.allowed", true).
		AssertProp("answer.reasons.0.from", "role").
		AssertProp("answer.reasons.0.says", "on clients they're assigned to").
		AssertProp("answer.reasons.0.outcome", "per_record")
	c.ActingAs(owner).Get(page+"&client_id="+itoa(mine.ID)).AssertOK().
		AssertProp("answer.allowed", true).
		AssertProp("answer.reasons.0.outcome", "holds").
		AssertProp("answer.reasons.0.decides", true)
	c.ActingAs(owner).Get(page+"&client_id="+itoa(theirs.ID)).AssertOK().
		AssertProp("answer.allowed", false).
		AssertProp("answer.reasons.0.outcome", "fails")

	contact := flaggedContact(t, c, mine, false, false)
	setPortalAccess(c, []string{"support.portal.tickets=billing"})
	c.ActingAs(owner).Get("/settings/check-access?user_id="+itoa(contact.ID)+"&permission=support.portal.tickets&client_id="+itoa(mine.ID)).AssertOK().
		AssertProp("answer.allowed", false).
		AssertProp("answer.reasons.0.from", "portal").
		AssertProp("answer.reasons.0.says", "on their own client, and when they're a billing contact")

	c.ActingAs(tech).Get("/settings/check-access").AssertForbidden()
}
