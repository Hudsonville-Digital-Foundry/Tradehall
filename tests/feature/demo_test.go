package feature_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/files"
	"tradehall/core/models"
	"tradehall/demo"
	"tradehall/modules/projects"
	"tradehall/modules/support"
	"tradehall/tests"
)

func withDemo(extra ...string) laraveltest.Option {
	env := map[string]string{"TRADEHALL_DEMO": "true", "TRADEHALL_DEMO_ANTHROPIC_KEY": "sk-ant-demo"}
	for i := 0; i+1 < len(extra); i += 2 {
		env[extra[i]] = extra[i+1]
	}

	return laraveltest.Env(env)
}

// verdict is the moderator's answer as the Claude API sends it.
func verdict(allowed bool, field, reason string) httpclienttest.Response {
	text, _ := json.Marshal(demo.Verdict{Allowed: allowed, Field: field, Reason: reason})

	return httpclienttest.JSON(map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
		"content":     []map[string]string{{"type": "text", "text": string(text)}},
		"stop_reason": "end_turn",
		"usage":       map[string]int{"input_tokens": 400, "output_tokens": 30},
	})
}

func TestTheDemoModeratesTextBeforeItIsSaved(t *testing.T) {
	c := tests.New(t, withDemo())
	claude := httpclienttest.New(c).Respond(claudeAPI, httpclienttest.NewSequence(
		verdict(false, "subject", "Advertising isn't allowed in the demo."),
		verdict(true, "", ""),
	))
	contact := tests.ContactOf(c, tests.Client(c))

	c.ActingAs(contact).From("/portal/tickets/create").Post("/portal/tickets", url.Values{
		"subject":  {"Cheap pills at example.biz"},
		"body":     {"Visit now."},
		"priority": {"normal"},
	}).AssertRedirectBackWithErrors("demo", "subject")
	c.AssertDatabaseMissing("tickets", db.Values{"subject": "Cheap pills at example.biz"})

	claude.AssertSent(func(req *httpclienttest.Request) bool {
		sent := string(req.Body)
		return req.Header.Get("x-api-key") == "sk-ant-demo" &&
			strings.Contains(sent, "Cheap pills at example.biz") &&
			strings.Contains(sent, `"json_schema"`) &&
			// Haiku takes no server-side fallbacks, so the request mustn't ask for them.
			strings.Contains(sent, `"model":"claude-haiku-5-5"`) && !strings.Contains(sent, "fallbacks") &&
			req.Header.Get("anthropic-beta") == ""
	})

	c.ActingAs(contact).Post("/portal/tickets", url.Values{
		"subject":  {"Printer offline"},
		"body":     {"The front desk printer stopped working."},
		"priority": {"normal"},
	}).AssertRedirectContains("/")
	c.AssertDatabaseHas("tickets", db.Values{"subject": "Printer offline"})
}

func TestTheDemoRefusesWhatItCannotCheck(t *testing.T) {
	c := tests.New(t, withDemo())
	claude := httpclienttest.New(c).Respond(claudeAPI, httpclienttest.Status(529))
	owner := tests.Owner(c)

	c.From("/login").Post("/login", url.Values{"email": {"nobody@tradehall.test"}, "password": {"hunter2"}}).
		AssertRedirectBackWithErrors("email")
	claude.AssertNothingSent()

	c.ActingAs(owner).From("/clients/create").Post("/clients", url.Values{"name": {"Harbor Dental"}}).
		AssertRedirectBackWithErrors("demo")
	c.AssertDatabaseMissing("clients", db.Values{"name": "Harbor Dental"})
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(string(req.Body), "Harbor Dental")
	})
}

func TestTheDemoSwitchesOffAccountsSecretsAgentsAndPayments(t *testing.T) {
	c := tests.New(t, withDemo())
	claude := httpclienttest.New(c).PreventStrayRequests()
	owner := tests.Owner(c)

	for _, path := range []string{
		"/settings/password", "/settings/profile", "/settings/email", "/settings/storage",
		"/settings/branding/code", "/settings/domains", "/settings/automation-secrets",
	} {
		method := c.ActingAs(owner).From("/settings").Put
		if path == "/settings/automation-secrets" {
			method = c.ActingAs(owner).From("/settings").Post
		}
		method(path, url.Values{"name": {"x"}}).AssertRedirectBackWithErrors("demo")
	}
	// An Inertia form gets the 303 Inertia follows with a GET, not a 302 it would PUT again.
	c.ActingAs(owner).WithHeader("X-Inertia", "true").WithoutRedirects().From("/settings/password").
		Put("/settings/password", url.Values{"password": {"x"}}).AssertStatus(303)
	c.ActingAs(owner).From("/agents").Post("/agents", url.Values{"name": {"Helper"}}).AssertRedirectBackWithErrors("demo")
	c.ActingAs(owner).From("/settings/users").Post(fmt.Sprintf("/settings/users/%d/deactivation", owner.ID), nil).
		AssertRedirectBackWithErrors("demo")
	c.ActingAs(owner).Get("/settings/backups/local/tradehall.dump").AssertNotFound()

	c.Post("/mcp", nil).AssertNotFound()
	c.Post("/stripe/webhook", nil).AssertNotFound()
	c.Get("/login").AssertOK().AssertHeader("X-Robots-Tag", "noindex, nofollow")

	claude.AssertNothingSent()
}

func TestTheDemoLimitsHowFastEachVisitorSaves(t *testing.T) {
	c := tests.New(t, withDemo("TRADEHALL_DEMO_WRITES_PER_MINUTE", "2"))
	httpclienttest.New(c).Respond(claudeAPI, verdict(true, "", ""))
	owner := tests.Owner(c)

	for i := range 2 {
		c.ActingAs(owner).Post("/clients", url.Values{"name": {fmt.Sprintf("Client %d", i)}}).AssertRedirectContains("/clients/")
	}
	c.ActingAs(owner).From("/clients/create").Post("/clients", url.Values{"name": {"Client 3"}}).
		AssertRedirectBackWithErrors("demo")
	c.AssertDatabaseMissing("clients", db.Values{"name": "Client 3"})

	c.WithIP("203.0.113.9").ActingAs(owner).Post("/clients", url.Values{"name": {"Client 4"}}).AssertRedirectContains("/clients/")
}

func TestTheDemoChecksEveryUpload(t *testing.T) {
	c := tests.New(t, withDemo("TRADEHALL_DEMO_UPLOAD_KB", "1"), laraveltest.FakeDisk(files.UploadsDisk))
	claude := httpclienttest.New(c).Respond(claudeAPI, verdict(true, "", ""))
	_, contact, project := clientProject(t, c)
	path := fmt.Sprintf("/portal/projects/%d/comments", project.ID)

	c.ActingAs(contact).Upload(path, url.Values{"body": {"Here's the floor plan."}},
		webtest.File{Field: "files[]", Name: "floor-plan.pdf", Content: pdf},
	).AssertRedirect(fmt.Sprintf("/portal/projects/%d", project.ID))
	if _, err := model.Query[projects.File]().WhereEq("name", "floor-plan.pdf").First(c.Context()); err != nil {
		t.Fatalf("the allowed upload wasn't kept: %v", err)
	}
	claude.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(string(req.Body), `"application/pdf"`)
	})

	c.ActingAs(contact).From(path).Upload(path, url.Values{"body": {"A program for you."}},
		webtest.File{Field: "files[]", Name: "setup.exe", Content: []byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00")},
	).AssertRedirectBackWithErrors("demo")
	c.ActingAs(contact).From(path).Upload(path, url.Values{"body": {"A big scan."}},
		webtest.File{Field: "files[]", Name: "scan.pdf", Content: append(bytes.Clone(pdf), bytes.Repeat([]byte(" "), 2048)...)},
	).AssertRedirectBackWithErrors("demo")
	c.AssertDatabaseMissing("project_comments", db.Values{"body": "A program for you."})
	c.AssertDatabaseMissing("project_comments", db.Values{"body": "A big scan."})
}

func TestADemoWithoutModerationCanSwitchUploadsOff(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{
		"TRADEHALL_DEMO": "true", "TRADEHALL_DEMO_MODERATION": "off", "TRADEHALL_DEMO_UPLOAD_FILES": "0",
	}), laraveltest.FakeDisk(files.UploadsDisk))
	claude := httpclienttest.New(c).PreventStrayRequests()
	_, contact, project := clientProject(t, c)
	path := fmt.Sprintf("/portal/projects/%d/comments", project.ID)

	c.ActingAs(contact).From(path).Upload(path, url.Values{"body": {"Here's the floor plan."}},
		webtest.File{Field: "files[]", Name: "floor-plan.pdf", Content: pdf},
	).AssertRedirectBackWithErrors("demo")
	c.AssertDatabaseMissing("project_comments", db.Values{"body": "Here's the floor plan."})

	// Text still saves, unchecked.
	c.ActingAs(contact).From(path).Post(path, url.Values{"body": {"See you Thursday."}}).AssertRedirect(fmt.Sprintf("/portal/projects/%d", project.ID))
	c.AssertDatabaseHas("project_comments", db.Values{"body": "See you Thursday."})
	claude.AssertNothingSent()
}

func TestTheDemoReachesNoOtherService(t *testing.T) {
	c := tests.New(t, withDemo())

	_, err := httpclient.Get(c.Context(), "https://api.stripe.com/v1/customers")
	if !errors.Is(err, demo.ErrOutbound) {
		t.Fatalf("a request to Stripe got %v, want the demo to refuse it", err)
	}
}

func TestTheDemoTellsPagesWhenItResets(t *testing.T) {
	c := tests.New(t, withDemo("TRADEHALL_DEMO_RESET_HOURS", "6"))
	c.TravelTo(time.Date(2026, 12, 7, 13, 20, 0, 0, time.UTC))

	shared := c.Get("/login").AssertOK().Prop[map[string]any]("demo")
	if shared["next_reset_at"] != "2026-12-07T18:00:00Z" || shared["password"] != demo.Password {
		t.Errorf("demo props %v", shared)
	}

	plain := tests.New(t)
	if plain.Get("/login").AssertOK().Prop[any]("demo") != nil {
		t.Error("an ordinary install shares demo props")
	}
}

func TestADemoResetStartsOverWithTheDemoData(t *testing.T) {
	// With uploads off, so the demo data's own files must still be written.
	c := tests.OnFile(t, withDemo("TRADEHALL_DEMO_MODERATION", "off", "TRADEHALL_DEMO_UPLOAD_FILES", "0"), laraveltest.FakeDisk(files.UploadsDisk))
	c.Command("migrate --force").AssertSuccessful()

	_, _, ticket := openTicket(t, c)
	disk, err := files.Uploads(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := disk.Put(c.Context(), "tickets/1/note.txt", []byte("left behind")); err != nil {
		t.Fatal(err)
	}

	if err := laravel.ServicesOf[*demo.Demo](c.Context()).Reset(c.Context()); err != nil {
		t.Fatal(err)
	}

	c.AssertDatabaseMissing("tickets", db.Values{"id": ticket.ID, "subject": "Wi-Fi drops"})
	c.AssertDatabaseHas("users", db.Values{"email": "owner@tradehall.test"})
	c.Disk(files.UploadsDisk).AssertMissing("tickets/1/note.txt")
	if _, err := model.Query[models.Client]().WhereEq("name", "Lakeshore Insurance Agency").First(c.Context()); err != nil {
		t.Errorf("the demo clients weren't seeded again: %v", err)
	}
	if _, err := model.Query[support.Ticket]().First(c.Context()); err != nil {
		t.Errorf("the demo tickets weren't seeded again: %v", err)
	}
}
