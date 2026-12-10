package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core"
	"tradehall/core/files"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/forms"
	"tradehall/modules/projects"
	"tradehall/tests"
)

// buildForm saves a form through the editor, as an owner.
func buildForm(t *testing.T, c *laraveltest.Client, values map[string]any) forms.Form {
	t.Helper()

	c.ActingAs(tests.Owner(c)).PostJSON("/forms", values).AssertRedirect("/forms")
	form, err := model.Query[forms.Form]().OrderByDesc("id").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return form
}

func scopeForm(t *testing.T, c *laraveltest.Client) forms.Form {
	t.Helper()

	defineField(t, c, "client", map[string]any{"label": "Referral source", "type": "text"})
	defineField(t, c, "project", map[string]any{"label": "Budget", "type": "number"})

	return buildForm(t, c, map[string]any{
		"name": "Project scope",
		"questions": []map[string]any{
			{"label": "About this form", "type": "section", "help": "Skip anything that doesn't apply. **Don't type passwords.**"},
			{"label": "What are we building?", "type": "long_text", "required": true, "maps_to": "record.description"},
			{"label": "Go-live date", "type": "date", "maps_to": "record.due_on"},
			{"label": "Budget", "type": "number", "maps_to": "record.custom.budget"},
			{"label": "How did you hear about us?", "type": "text", "maps_to": "client.custom.referral_source"},
			{"label": "Rooms", "type": "multi_select", "options": []string{"Office", "Warehouse", "Lobby"}},
			{"label": "Team", "type": "table", "options": []string{"Name", "Role"}, "rows": [][]string{{"Todd Becker", ""}}},
			{"label": "Floor plans", "type": "file"},
		},
	})
}

func TestStaffBuildIntakeForms(t *testing.T) {
	c := tests.New(t)
	form := scopeForm(t, c)

	keys := []string{}
	for _, question := range form.Questions.V {
		keys = append(keys, question.Key)
	}
	if fmt.Sprint(keys) != "[about_this_form what_are_we_building go_live_date budget how_did_you_hear_about_us rooms team floor_plans]" {
		t.Errorf("keys %v", keys)
	}
	if team := form.Questions.V[6]; len(team.Rows) != 1 || team.Rows[0][0] != "Todd Becker" {
		t.Errorf("table rows %+v", team.Rows)
	}

	owner := tests.Owner(c)
	c.ActingAs(owner).PostJSON("/forms", map[string]any{"name": "Empty"}).AssertInvalid("questions")
	c.ActingAs(owner).PostJSON("/forms", map[string]any{
		"name": "Bad", "questions": []map[string]any{{"label": "Pick", "type": "select"}},
	}).AssertInvalid("questions.0.options")
	c.ActingAs(owner).PostJSON("/forms", map[string]any{
		"name": "Bad", "creates": "spaceship", "questions": []map[string]any{{"label": "Name", "type": "text"}},
	}).AssertInvalid("creates")

	// Renaming a question keeps its key, so answers and scripts keep working.
	questions := form.Questions.V
	questions[1].Label = "What should we build?"
	c.ActingAs(owner).PutJSON(fmt.Sprintf("/forms/%d", form.ID), map[string]any{"name": "Project scope", "questions": questions}).
		AssertRedirect("/forms")
	saved, _ := model.Find[forms.Form](c.Context(), form.ID)
	if saved.Questions.V[1].Key != "what_are_we_building" || saved.Questions.V[1].Label != "What should we build?" {
		t.Errorf("renamed question %+v", saved.Questions.V[1])
	}

	staff := tests.StaffWith(c, "forms.requests.view")
	c.ActingAs(staff).Get("/forms/create").AssertForbidden()
	c.ActingAs(staff).PostJSON("/forms", map[string]any{"name": "X"}).AssertForbidden()
	tests.Page(c.ActingAs(staff).Get("/forms"), "Forms/Index").AssertOK()
	tests.Page(c.ActingAs(owner).Get("/forms/create?template=website-discovery"), "Forms/Edit").AssertOK()
	c.ActingAs(tests.StaffWith(c, "clients.view")).Get("/forms").AssertForbidden()
}

func TestTheTemplatesAreValidForms(t *testing.T) {
	c := tests.New(t)
	for _, template := range forms.Templates() {
		page := tests.Page(c.ActingAs(tests.Owner(c)).Get("/forms/create?template="+template.Slug), "Forms/Edit")
		form := page.Prop[map[string]any]("form")
		encoded, err := json.Marshal(form)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]any
		if err := json.Unmarshal(encoded, &values); err != nil {
			t.Fatal(err)
		}
		c.ActingAs(tests.Owner(c)).PostJSON("/forms", values).AssertRedirect("/forms")
	}
}

func TestClientsFillInFormsSentForAProject(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	mails := mailtest.New(c)
	form := scopeForm(t, c)
	client, contact, project := clientProject(t, c)
	sender := tests.StaffWith(c, "forms.requests.send", "forms.requests.view")

	c.ActingAs(tests.StaffWith(c, "forms.requests.view")).PostJSON("/form-requests", map[string]any{
		"form_id": form.ID, "client_id": client.ID,
	}).AssertForbidden()

	other, _, otherProject := clientProject(t, c)
	_ = other
	c.ActingAs(sender).PostJSON("/form-requests", map[string]any{
		"form_id": form.ID, "client_id": client.ID, "record": fmt.Sprintf("project:%d", otherProject.ID),
	}).AssertInvalid("record")

	c.ActingAs(sender).PostJSON("/form-requests", map[string]any{
		"form_id": form.ID, "client_id": client.ID, "record": fmt.Sprintf("project:%d", project.ID),
		"message": "A few questions before we start.",
	}).AssertRedirectContains("/form-requests/")

	request, err := model.Query[forms.Request]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if request.Title != "Project scope: Office network refresh" || request.Status != forms.Open || *request.RecordID != project.ID {
		t.Errorf("request %+v", request)
	}
	mails.AssertQueued[forms.RequestedMail](func(m forms.RequestedMail, _ mail.QueuedEmail) bool {
		return m.Message == "A few questions before we start."
	})
	tests.Page(c.ActingAs(contact).Get(fmt.Sprintf("/portal/forms/%d", request.ID)), "Forms/Portal/Show").AssertOK()
	staffProject := tests.Page(c.ActingAs(tests.Owner(c)).Get(fmt.Sprintf("/projects/%d", project.ID)), "Projects/Show")
	if requests := staffProject.Prop[[]any]("form_requests"); len(requests) != 1 {
		t.Errorf("the project lists %d forms, want 1", len(requests))
	}

	// A draft keeps answers without the required ones.
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/forms/%d/draft", request.ID), map[string]any{
		"answers": map[string]any{"budget": "4000"},
	}).AssertRedirect(fmt.Sprintf("/portal/forms/%d", request.ID))
	draft, _ := model.Find[forms.Request](c.Context(), request.ID)
	if draft.Status != forms.Open || draft.Answers.V["budget"] != float64(4000) {
		t.Errorf("draft %+v", draft)
	}
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/forms/%d/submission", request.ID), map[string]any{
		"answers": map[string]any{"budget": "lots"},
	}).AssertInvalid("answers.what_are_we_building", "answers.budget")

	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/forms/%d/submission", request.ID),
		url.Values{
			"answers[what_are_we_building]":      {"Wi-Fi for the second floor."},
			"answers[go_live_date]":              {"2027-02-01"},
			"answers[budget]":                    {"4500"},
			"answers[how_did_you_hear_about_us]": {"Our accountant"},
			"answers[rooms][]":                   {"Office", "Lobby"},
			"answers[team][0][0]":                {"Todd Becker"},
			"answers[team][0][1]":                {"Owner"},
			"answers[team][1][0]":                {"Dana"},
			"answers[team][1][1]":                {"Office manager"},
			"answers[team][2][0]":                {""},
		},
		webtest.File{Field: "files[floor_plans][]", Name: "second-floor.pdf", Content: pdf},
	).AssertRedirect(fmt.Sprintf("/portal/forms/%d", request.ID))

	submitted, _ := model.Find[forms.Request](c.Context(), request.ID)
	answers := submitted.Answers.V
	if submitted.Status != forms.Submitted || submitted.SubmittedBy == nil || *submitted.SubmittedBy != contact.ID {
		t.Fatalf("request %+v", submitted)
	}
	if fmt.Sprint(answers["rooms"]) != "[Office Lobby]" || fmt.Sprint(answers["team"]) != "[[Todd Becker Owner] [Dana Office manager]]" {
		t.Errorf("answers %v", answers)
	}
	if plans, _ := answers["floor_plans"].([]any); len(plans) != 1 {
		t.Errorf("floor plans %v", answers["floor_plans"])
	}

	updated, _ := model.Find[projects.Project](c.Context(), project.ID)
	if updated.Description == nil || *updated.Description != "Wi-Fi for the second floor." || updated.DueOn == nil || updated.DueOn.String() != "2027-02-01" {
		t.Errorf("project %+v", updated)
	}
	if budget := valuesOf(t, c, "project", project.ID)["budget"]; budget != float64(4500) {
		t.Errorf("project budget %v", budget)
	}
	if source := valuesOf(t, c, "client", client.ID)["referral_source"]; source != "Our accountant" {
		t.Errorf("client referral source %v", source)
	}
	mails.AssertQueued[forms.SubmittedMail](func(m forms.SubmittedMail, sent mail.QueuedEmail) bool {
		return m.Person == contact.Name
	})
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "module": "forms"})

	upload, err := model.Query[forms.Upload]().WhereEq("request_id", request.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/forms/%d/files/%d", request.ID, upload.ID)).AssertOK()
	c.ActingAs(sender).Get(fmt.Sprintf("/form-requests/%d/files/%d", request.ID, upload.ID)).AssertOK()
	tests.Page(c.ActingAs(sender).Get(fmt.Sprintf("/form-requests/%d", request.ID)), "Forms/Request").AssertOK()

	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/forms/%d/submission", request.ID), map[string]any{
		"answers": map[string]any{"what_are_we_building": "Changed my mind"},
	}).AssertInvalid("form")

	c.ActingAs(sender).From(fmt.Sprintf("/form-requests/%d", request.ID)).Post(fmt.Sprintf("/form-requests/%d/reopening", request.ID), nil).AssertRedirect(fmt.Sprintf("/form-requests/%d", request.ID))
	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/forms/%d/submission", request.ID), map[string]any{
		"answers": map[string]any{"what_are_we_building": "Wi-Fi and cameras."},
	}).AssertRedirect(fmt.Sprintf("/portal/forms/%d", request.ID))
	resubmitted, _ := model.Find[forms.Request](c.Context(), request.ID)
	if plans, _ := resubmitted.Answers.V["floor_plans"].([]any); len(plans) != 1 {
		t.Errorf("a resubmission without new files should keep the first ones: %v", resubmitted.Answers.V)
	}

	stranger := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(stranger).Get(fmt.Sprintf("/portal/forms/%d", request.ID)).AssertNotFound()
	c.ActingAs(stranger).Get(fmt.Sprintf("/portal/forms/%d/files/%d", request.ID, upload.ID)).AssertNotFound()
	c.ActingAs(stranger).PostJSON(fmt.Sprintf("/portal/forms/%d/draft", request.ID), map[string]any{}).AssertNotFound()
}

func TestClientsRequestNewProjectsWithAForm(t *testing.T) {
	c := tests.New(t)
	form := buildForm(t, c, map[string]any{
		"name": "New project request", "clients_can_start": true, "creates": "project",
		"questions": []map[string]any{
			{"label": "Project name", "type": "text", "required": true, "maps_to": "record.name"},
			{"label": "What do you need?", "type": "long_text", "maps_to": "record.description"},
		},
	})
	hidden := buildForm(t, c, map[string]any{"name": "Staff only", "questions": []map[string]any{{"label": "Q", "type": "text"}}})
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)

	index := tests.Page(c.ActingAs(contact).Get("/portal/forms"), "Forms/Portal/Index")
	if startable := index.Prop[[]any]("startable"); len(startable) != 1 {
		t.Errorf("the portal offers %d forms to start, want 1", len(startable))
	}
	c.ActingAs(contact).PostJSON("/portal/form-starts", map[string]any{"form_id": hidden.ID}).AssertNotFound()
	c.ActingAs(contact).PostJSON("/portal/form-starts", map[string]any{"form_id": form.ID}).AssertRedirectContains("/portal/forms/")
	c.ActingAs(contact).PostJSON("/portal/form-starts", map[string]any{"form_id": form.ID}).AssertRedirectContains("/portal/forms/")

	requests, err := model.Query[forms.Request]().WhereEq("client_id", client.ID).Get(c.Context())
	if err != nil || len(requests) != 1 {
		t.Fatalf("starting twice should pick up the first: %d requests, %v", len(requests), err)
	}

	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/forms/%d/submission", requests[0].ID), map[string]any{
		"answers": map[string]any{"project_name": "Security cameras", "what_do_you_need": "Four cameras out front."},
	}).AssertRedirect(fmt.Sprintf("/portal/forms/%d", requests[0].ID))

	project, err := model.Query[projects.Project]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if project.Name != "Security cameras" || project.Description == nil || *project.Description != "Four cameras out front." {
		t.Errorf("project %+v", project)
	}
	request, _ := model.Find[forms.Request](c.Context(), requests[0].ID)
	if request.RecordType == nil || *request.RecordType != "project" || *request.RecordID != project.ID {
		t.Errorf("request %+v should be attached to the new project", request)
	}
	if request.Title != "New project request: Security cameras" {
		t.Errorf("title %q", request.Title)
	}
}

func TestAgentsSendFormsAndReadAnswers(t *testing.T) {
	c := tests.New(t)
	mailtest.New(c)
	form := buildForm(t, c, map[string]any{"name": "Onboarding", "questions": []map[string]any{{"label": "Main contact", "type": "text"}}})
	client, contact, project := clientProject(t, c)
	staff := tests.StaffWith(c, "forms.requests.send", "forms.requests.view")
	registry := core.RegistryFrom(c.Context())
	call := func(user *models.User, name string, input map[string]any) (any, error) {
		encoded, _ := json.Marshal(input)
		return registry.Call(c.Context(), user, name, tools.Invocation{Arguments: jsontext.Value(encoded)})
	}

	if _, err := call(staff, "forms_send", map[string]any{"form_id": form.ID, "client_id": client.ID, "record_type": "project", "record_id": project.ID + 100}); err == nil {
		t.Error("sending for another client's record should fail")
	}
	result, err := call(staff, "forms_send", map[string]any{"form_id": form.ID, "client_id": client.ID, "record_type": "project", "record_id": project.ID})
	if err != nil {
		t.Fatal(err)
	}
	sent := result.(map[string]any)["request"].(forms.Request)

	c.ActingAs(contact).PostJSON(fmt.Sprintf("/portal/forms/%d/submission", sent.ID), map[string]any{
		"answers": map[string]any{"main_contact": "Todd"},
	}).AssertRedirect(fmt.Sprintf("/portal/forms/%d", sent.ID))

	got, err := call(staff, "forms_get_request", map[string]any{"request_id": sent.ID})
	if err != nil {
		t.Fatal(err)
	}
	if answers := got.(map[string]any)["request"].(forms.Request).Answers.V; answers["main_contact"] != "Todd" {
		t.Errorf("answers %v", answers)
	}
	if _, err := call(tests.StaffWith(c, "clients.view"), "forms_get_request", map[string]any{"request_id": sent.ID}); err == nil {
		t.Error("reading answers needs forms.requests.view")
	}
	if _, err := call(staff, "forms_reopen_request", map[string]any{"request_id": sent.ID}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("form_requests", db.Values{"id": sent.ID, "status": forms.Open, "submitted_at": nil})
	if _, err := call(staff, "forms_reopen_request", map[string]any{"request_id": sent.ID}); tools.KindOf(err) != tools.KindInvalidInput {
		t.Errorf("reopening an open form: %v", err)
	}
}
