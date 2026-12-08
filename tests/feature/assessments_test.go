package feature_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/catalog"
	"tradehall/core/files"
	"tradehall/modules/assessments"
	"tradehall/modules/leads"
	"tradehall/tests"
)

func techCheckup(t *testing.T, c *laraveltest.Client) assessments.Template {
	t.Helper()
	template, err := model.Query[assessments.Template]().WhereEq("name", "Tech Checkup").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return template
}

func bookedLead(t *testing.T, c *laraveltest.Client) leads.Lead {
	t.Helper()
	lead, err := leads.Create(c.Context(), leads.Details{Company: "Lakeshore Insurance Agency"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := leads.Move(c.Context(), &lead, leads.CheckupBooked, "", nil); err != nil {
		t.Fatal(err)
	}

	return lead
}

func startCheckup(t *testing.T, c *laraveltest.Client, lead leads.Lead) assessments.Assessment {
	t.Helper()
	c.ActingAs(tests.Owner(c)).PostJSON("/checkups", map[string]any{
		"template_id": techCheckup(t, c).ID, "lead_id": lead.ID, "performed_on": "2027-01-12",
	}).AssertRedirectContains("/checkups/")
	assessment, err := model.Query[assessments.Assessment]().WhereEq("lead_id", lead.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return assessment
}

func answer(c *laraveltest.Client, assessment assessments.Assessment, key string, body map[string]any) *webtest.Response {
	return c.ActingAs(tests.Owner(c)).From(fmt.Sprintf("/checkups/%d", assessment.ID)).
		PutJSON(fmt.Sprintf("/checkups/%d/answers/%s", assessment.ID, key), body)
}

func answerOf(t *testing.T, c *laraveltest.Client, assessment assessments.Assessment, key string) assessments.Answer {
	t.Helper()
	found, err := model.Query[assessments.Answer]().WhereEq("assessment_id", assessment.ID).WhereEq("item_key", key).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestCheckupsNeedTheirPermissions(t *testing.T) {
	c := tests.New(t)
	client := tests.Client(c)

	c.Get("/checkups").AssertRedirect("/login")
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/checkups").AssertForbidden()
	c.ActingAs(tests.ContactOf(c, client)).Get("/checkups").AssertForbidden()
	viewer := tests.StaffWith(c, "assessments.assessments.view")
	c.ActingAs(viewer).Get("/settings/checkups").AssertForbidden()
	c.ActingAs(viewer).PostJSON("/checkups", map[string]any{
		"template_id": techCheckup(t, c).ID, "client_id": client.ID, "performed_on": "2027-01-12",
	}).AssertForbidden()
	c.AssertDatabaseCount("assessments", 0)

	tests.Page(c.ActingAs(viewer).Get("/checkups"), "Assessments/Index")
	tests.Page(c.ActingAs(viewer).Get("/clients/"+itoa(client.ID)+"/checkups"), "Assessments/ClientTab")
	tests.Page(c.ActingAs(tests.Owner(c)).Get("/checkups/create"), "Assessments/Create")
}

func TestTheDefaultChecklistCoversTheBasics(t *testing.T) {
	c := tests.New(t)
	template := techCheckup(t, c)

	seen := map[string]bool{}
	titles := []string{}
	insurance := 0
	for _, section := range template.Sections.V {
		titles = append(titles, section.Title)
		for _, item := range section.Items {
			if seen[item.Key] {
				t.Errorf("key %q is used twice", item.Key)
			}
			seen[item.Key] = true
			if item.Kind == assessments.KindCheck && (item.Risk == "" || item.Finding == "" || item.Recommendation == "") {
				t.Errorf("check %q needs a risk, finding, and recommendation", item.Key)
			}
			if item.Insurance {
				insurance++
			}
		}
	}
	for _, want := range []string{"Internet and network", "Accounts and sign-in", "Backups", "Cyber insurance"} {
		if !strings.Contains(strings.Join(titles, "|"), want) {
			t.Errorf("no %q section in %v", want, titles)
		}
	}
	if template.ItemCount() < 40 || insurance < 8 {
		t.Errorf("%d items, %d for insurance", template.ItemCount(), insurance)
	}
}

func TestAFailingAnswerBecomesAFinding(t *testing.T) {
	c := tests.New(t)
	lead := bookedLead(t, c)
	assessment := startCheckup(t, c, lead)
	if assessment.Company != "Lakeshore Insurance Agency" || assessment.Status != assessments.InProgress || assessment.PerformedOn.String() != "2027-01-12" {
		t.Fatalf("assessment %+v", assessment)
	}

	answer(c, assessment, "mfa_email", map[string]any{"value": "no", "note": "Owner turned it off."}).AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))
	mfa := answerOf(t, c, assessment, "mfa_email")
	if mfa.Risk == nil || *mfa.Risk != assessments.Critical || *mfa.Note != "Owner turned it off." {
		t.Fatalf("mfa answer %+v", mfa)
	}

	answer(c, assessment, "guest_wifi", map[string]any{"value": "unsure"})
	answer(c, assessment, "guest_wifi", map[string]any{"risk": "low", "finding": "Guests share the office Wi-Fi password."})
	wifi := answerOf(t, c, assessment, "guest_wifi")
	if *wifi.Risk != assessments.Low || *wifi.Value != "unsure" || *wifi.Finding != "Guests share the office Wi-Fi password." {
		t.Fatalf("wifi answer %+v", wifi)
	}
	// A note on its own keeps the risk the tech chose.
	answer(c, assessment, "guest_wifi", map[string]any{"note": "Ask the landlord."})
	if wifi = answerOf(t, c, assessment, "guest_wifi"); *wifi.Risk != assessments.Low {
		t.Fatalf("the note reset the risk: %+v", wifi)
	}

	answer(c, assessment, "restore_tested", map[string]any{"value": "no"})
	answer(c, assessment, "restore_tested", map[string]any{"value": "yes"})
	if restore := answerOf(t, c, assessment, "restore_tested"); restore.Risk != nil {
		t.Fatalf("a passing answer is still a finding: %+v", restore)
	}
	answer(c, assessment, "people", map[string]any{"value": "12"})

	answer(c, assessment, "mfa_email", map[string]any{"value": "maybe"}).AssertInvalid("value")
	answer(c, assessment, "not_a_question", map[string]any{"value": "yes"}).AssertNotFound()

	res := tests.Page(c.ActingAs(tests.Owner(c)).Get(fmt.Sprintf("/checkups/%d", assessment.ID)), "Assessments/Show")
	findings := res.Prop[[]map[string]any]("findings")
	if len(findings) != 2 || findings[0]["item_key"] != "mfa_email" || findings[1]["item_key"] != "guest_wifi" {
		t.Fatalf("findings %v", findings)
	}
	if findings[0]["insurance"] != true || findings[0]["recommendation"] == "" {
		t.Errorf("the MFA finding lost its checklist words: %v", findings[0])
	}
	if row := res.Prop[map[string]any]("assessment"); row["answered"] != float64(4) {
		t.Errorf("answered = %v", row["answered"])
	}
}

func TestFinishingACheckupMovesItsLead(t *testing.T) {
	c := tests.New(t)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	lead := bookedLead(t, c)
	assessment := startCheckup(t, c, lead)
	answer(c, assessment, "mfa_email", map[string]any{"value": "no"})
	answer(c, assessment, "restore_tested", map[string]any{"value": "unsure"})

	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/checkups/%d/completion", assessment.ID), map[string]any{
		"summary": "Good bones. Turn on MFA and test the backups.",
	}).AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))

	done, _ := model.Find[assessments.Assessment](c.Context(), assessment.ID)
	if done.Status != assessments.Completed || done.CompletedAt == nil || *done.Summary != "Good bones. Turn on MFA and test the backups." {
		t.Fatalf("assessment %+v", done)
	}
	moved, _ := model.Find[leads.Lead](c.Context(), lead.ID)
	if moved.Stage != leads.CheckupDone {
		t.Errorf("lead stage = %s", moved.Stage)
	}
	events.AssertDispatched(func(e catalog.Event) bool {
		if e.Key != "assessments.assessment_completed" {
			return false
		}
		counts := e.Data["counts"].(map[assessments.Risk]int)

		return counts[assessments.Critical] == 1 && counts[assessments.High] == 1
	})

	// Answers are locked until it's reopened.
	c.ActingAs(tests.Owner(c)).Delete(fmt.Sprintf("/checkups/%d/completion", assessment.ID)).AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))
	if reopened, _ := model.Find[assessments.Assessment](c.Context(), assessment.ID); reopened.Status != assessments.InProgress {
		t.Errorf("status after reopening = %s", reopened.Status)
	}

	// Converting the lead files its checkups under the new client.
	c.ActingAs(tests.Owner(c)).PostJSON(fmt.Sprintf("/leads/%d/conversion", lead.ID), map[string]any{}).AssertRedirectContains("/clients/")
	converted, _ := model.Find[assessments.Assessment](c.Context(), assessment.ID)
	if converted.ClientID == nil {
		t.Fatal("the checkup didn't follow the lead to its client")
	}
	res := tests.Page(c.ActingAs(tests.Owner(c)).Get("/clients/"+itoa(*converted.ClientID)+"/checkups"), "Assessments/ClientTab")
	if len(res.Prop[[]any]("assessments")) != 1 {
		t.Error("the client tab doesn't list the checkup")
	}

	out := runTool(t, c, tests.Owner(c), "assessments_get", map[string]any{"assessment_id": assessment.ID})
	if !strings.Contains(out, `"item_key":"mfa_email"`) || !strings.Contains(out, "Good bones") {
		t.Errorf("assessments_get = %s", out)
	}
}

func pngPhoto(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestCheckupPhotos(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	assessment := startCheckup(t, c, bookedLead(t, c))
	path := fmt.Sprintf("/checkups/%d/photos", assessment.ID)
	owner := tests.Owner(c)

	c.ActingAs(owner).From(fmt.Sprintf("/checkups/%d", assessment.ID)).
		Upload(path, url.Values{"item_key": {"closet_secured"}, "caption": {"Network closet"}},
			webtest.File{Field: "photo", Name: "closet.png", Content: pngPhoto(t)}).
		AssertRedirect(fmt.Sprintf("/checkups/%d", assessment.ID))
	c.ActingAs(owner).From(fmt.Sprintf("/checkups/%d", assessment.ID)).
		Upload(path, url.Values{}, webtest.File{Field: "photo", Name: "notes.html", Content: []byte("<script>alert(1)</script>")}).
		AssertRedirectBackWithErrors("photo")

	photo, err := model.Query[assessments.Photo]().WhereEq("assessment_id", assessment.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if photo.ContentType != "image/png" || *photo.ItemKey != "closet_secured" {
		t.Fatalf("photo %+v", photo)
	}
	c.AssertDatabaseCount("assessment_photos", 1)

	shown := c.ActingAs(tests.StaffWith(c, "assessments.assessments.view")).Get(fmt.Sprintf("%s/%d", path, photo.ID))
	shown.AssertOK()
	if shown.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(shown.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("headers %v", shown.Header)
	}
	c.ActingAs(tests.ContactOf(c, tests.Client(c))).Get(fmt.Sprintf("%s/%d", path, photo.ID)).AssertForbidden()

	c.ActingAs(owner).From(fmt.Sprintf("/checkups/%d", assessment.ID)).Delete(fmt.Sprintf("%s/%d", path, photo.ID))
	c.AssertDatabaseCount("assessment_photos", 0)
}

func TestEditingAChecklistLeavesStartedCheckupsAlone(t *testing.T) {
	c := tests.New(t)
	template := techCheckup(t, c)
	assessment := startCheckup(t, c, bookedLead(t, c))
	owner := tests.Owner(c)

	c.ActingAs(owner).PostJSON("/settings/checkups", map[string]any{"copy_from": template.ID}).AssertRedirectContains("/settings/checkups/")
	c.AssertDatabaseCount("checklist_templates", 2)

	c.ActingAs(owner).PutJSON(fmt.Sprintf("/settings/checkups/%d", template.ID), map[string]any{
		"name": "Quick checkup", "active": true,
		"sections": []map[string]any{{
			"title": "Basics",
			"items": []map[string]any{
				{"key": "mfa_email", "prompt": "MFA on email?", "kind": "check", "risk": "critical", "finding": "No MFA.", "recommendation": "Turn it on."},
				{"prompt": "Is the server closet locked?", "kind": "check"},
				{"prompt": "Who is the IT contact?", "kind": "text", "risk": "high"},
			},
		}},
	}).AssertRedirect(fmt.Sprintf("/settings/checkups/%d/edit", template.ID))

	edited, _ := model.Find[assessments.Template](c.Context(), template.ID)
	items := edited.Sections.V[0].Items
	if edited.Name != "Quick checkup" || len(items) != 3 || items[0].Key != "mfa_email" ||
		items[1].Key != "is_the_server_closet_locked" || items[1].Risk != assessments.Medium || items[2].Risk != "" {
		t.Fatalf("template %+v", edited.Sections.V)
	}

	started, _ := model.Find[assessments.Assessment](c.Context(), assessment.ID)
	if started.Name != "Tech Checkup" || len(started.Sections.V) != len(template.Sections.V) {
		t.Error("editing the checklist changed a checkup already started")
	}

	c.ActingAs(owner).From(fmt.Sprintf("/settings/checkups/%d/edit", template.ID)).
		PutJSON(fmt.Sprintf("/settings/checkups/%d", template.ID), map[string]any{
			"name": "Broken", "sections": []map[string]any{{"title": "Basics", "items": []map[string]any{{"prompt": "", "kind": "dance"}}}},
		}).AssertInvalid("sections.0.items.0.prompt", "sections.0.items.0.kind")
}
