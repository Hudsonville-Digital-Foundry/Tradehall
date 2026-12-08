package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/settings"
	"tradehall/modules/support"
	"tradehall/tests"
	"tradehall/updates"
)

func formatted(html string, want ...string) bool {
	for _, part := range want {
		if !strings.Contains(html, part) {
			return false
		}
	}

	return !strings.Contains(html, "<script") && !strings.Contains(html, "javascript:")
}

func TestReleaseNotesShowFormatted(t *testing.T) {
	c, _ := withUpdater(t)
	checked := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	notes := "### After you update\n\n1. **Turn on booking** under Settings > Booking.\n2. See [Leads](https://example.test/leads).\n\n<script>alert(1)</script>"
	err := settings.Put(c.Context(), "updates.status", updates.Status{CheckedAt: &checked, Latest: &updates.Release{Version: next("minor"), Notes: notes}})
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(tests.Owner(c)).Get("/settings/updates").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("notes_html", func(html string) bool {
			return formatted(html, "<h3>After you update</h3>", "<ol>", "<strong>Turn on booking</strong>", `<a href="https://example.test/leads">`)
		})
	})
}

func TestNotesTypedInABoxShowFormattedWithTheirLineBreaks(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)
	notes := "Gate code 1234\nAsk for **Dana**\n\n- Router in the closet\n- <script>alert(1)</script>"
	if err := model.Update(c.Context(), client, db.Values{"notes": notes}); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).Get(fmt.Sprintf("/clients/%d", client.ID)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("notes_html", func(html string) bool {
			return formatted(html, "Gate code 1234<br>", "<strong>Dana</strong>", "<li>Router in the closet</li>")
		})
	})
}

func TestStaffTicketRepliesAreFormattedAndClientRepliesStayAsWritten(t *testing.T) {
	c := tests.New(t)
	sent := mailtest.New(c)
	staff := tests.Owner(c)
	_, contact, ticket := openTicket(t, c)

	c.ActingAs(staff).Post(fmt.Sprintf("/tickets/%d/replies", ticket.ID), url.Values{"body": {"Try this:\n\n1. **Restart** the router\n2. Wait a minute"}}).AssertRedirectContains("/")
	c.ActingAs(contact).Post(fmt.Sprintf("/portal/tickets/%d/replies", ticket.ID), url.Values{"body": {"Thanks, it works\n--\nTodd"}}).AssertRedirectContains("/")

	for _, page := range []*webtest.Response{
		c.ActingAs(staff).Get(fmt.Sprintf("/tickets/%d", ticket.ID)),
		c.ActingAs(contact).Get(fmt.Sprintf("/portal/tickets/%d", ticket.ID)),
	} {
		replies := page.AssertOK().Prop[[]support.TicketReply]("replies")
		if len(replies) != 3 {
			t.Fatalf("%d replies", len(replies))
		}
		if replies[0].BodyHTML != "" || replies[2].BodyHTML != "" {
			t.Errorf("a client's words were rendered: %q, %q", replies[0].BodyHTML, replies[2].BodyHTML)
		}
		if !formatted(string(replies[1].BodyHTML), "<strong>Restart</strong>", "<li>Wait a minute</li>") {
			t.Errorf("the staff reply rendered as %q", replies[1].BodyHTML)
		}
	}

	emailed := func(m support.ClientReplyMail, email *mail.Email) bool {
		return strings.Contains(email.HTML, "<strong>Restart</strong>") && !strings.Contains(email.HTML, "**")
	}
	if len(sent.Sent[support.ClientReplyMail]()) > 0 {
		sent.AssertSent(emailed)
	} else {
		sent.AssertQueued(func(m support.ClientReplyMail, email mail.QueuedEmail) bool { return emailed(m, email.Email) })
	}
}
