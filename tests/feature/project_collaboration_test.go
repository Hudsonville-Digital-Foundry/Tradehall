package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"tradehall/core/files"
	"tradehall/core/models"
	"tradehall/modules/projects"
	"tradehall/tests"
)

func clientProject(t *testing.T, c *laraveltest.Client) (*models.Client, *models.User, projects.Project) {
	t.Helper()

	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	project := projects.Project{ClientID: client.ID, Name: "Office network refresh"}
	if err := model.Create(c.Context(), &project); err != nil {
		t.Fatal(err)
	}
	project, err := model.Find[projects.Project](c.Context(), project.ID)
	if err != nil {
		t.Fatal(err)
	}

	return client, contact, project
}

func TestStaffChooseWhatTheClientSeesOfAProject(t *testing.T) {
	c := tests.New(t)
	_, contact, project := clientProject(t, c)
	task := projects.Task{ProjectID: project.ID, Title: "Survey the second floor", VisibleToClient: true}
	if err := model.Create(c.Context(), &task); err != nil {
		t.Fatal(err)
	}
	if !project.PortalVisible || !project.PortalTasks || !project.PortalMilestones {
		t.Fatalf("a new project should be shared in full: %+v", project)
	}

	page := tests.Page(c.ActingAs(contact).Get(fmt.Sprintf("/portal/projects/%d", project.ID)), "Projects/Portal/Show").AssertOK()
	if tasks := page.Prop[[]any]("tasks"); len(tasks) != 1 {
		t.Errorf("client sees %d tasks, want 1", len(tasks))
	}

	manager := tests.StaffWith(c, "projects.projects.manage", "projects.projects.view")
	c.ActingAs(tests.StaffWith(c, "projects.projects.view")).
		PutJSON(fmt.Sprintf("/projects/%d/portal", project.ID), map[string]any{"portal_visible": true}).AssertForbidden()
	c.ActingAs(manager).PutJSON(fmt.Sprintf("/projects/%d/portal", project.ID), map[string]any{
		"portal_visible": true, "portal_tasks": false, "portal_milestones": true,
	}).AssertRedirect(fmt.Sprintf("/projects/%d", project.ID))

	page = tests.Page(c.ActingAs(contact).Get(fmt.Sprintf("/portal/projects/%d", project.ID)), "Projects/Portal/Show")
	if tasks := page.Prop[[]any]("tasks"); len(tasks) != 0 {
		t.Errorf("client sees %d tasks after staff hid them", len(tasks))
	}

	c.ActingAs(manager).PutJSON(fmt.Sprintf("/projects/%d/portal", project.ID), map[string]any{"portal_visible": false}).AssertRedirect(fmt.Sprintf("/projects/%d", project.ID))
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/projects/%d", project.ID)).AssertNotFound()
	c.ActingAs(contact).Post(fmt.Sprintf("/portal/projects/%d/comments", project.ID), url.Values{"body": {"Hello?"}}).AssertNotFound()
	list := tests.Page(c.ActingAs(contact).Get("/portal/projects"), "Projects/Portal/Index")
	if listed := list.Prop[[]any]("projects"); len(listed) != 0 {
		t.Errorf("a hidden project is listed in the portal")
	}
}

func TestClientsAndStaffDiscussAProjectWithFiles(t *testing.T) {
	c := tests.New(t, laraveltest.FakeDisk(files.UploadsDisk))
	mails := mailtest.New(c)
	client, contact, project := clientProject(t, c)

	c.ActingAs(contact).Upload(fmt.Sprintf("/portal/projects/%d/comments", project.ID),
		url.Values{"body": {"Here's the floor plan."}, "internal": {"true"}},
		webtest.File{Field: "files[]", Name: "floor-plan.pdf", Content: pdf},
	).AssertRedirect(fmt.Sprintf("/portal/projects/%d", project.ID))

	comment, err := model.Query[projects.Comment]().WhereEq("project_id", project.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if comment.Internal || comment.Body != "Here's the floor plan." {
		t.Errorf("client comment %+v: a client can't post internal notes", comment)
	}
	file, err := model.Query[projects.File]().WhereEq("comment_id", comment.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if file.Name != "floor-plan.pdf" || file.ContentType != "application/pdf" {
		t.Errorf("file %+v", file)
	}
	c.Disk(files.UploadsDisk).AssertExists(file.Path)
	c.AssertDatabaseHas("activities", db.Values{"client_id": client.ID, "module": "projects", "visible_to_client": true})
	mails.AssertQueuedTimes[projects.MessageMail](0)

	staff := tests.StaffWith(c, "projects.projects.manage", "projects.projects.view")
	c.ActingAs(staff).Get(fmt.Sprintf("/projects/%d/files/%d", project.ID, file.ID)).AssertOK().AssertHeaderContains("Content-Disposition", "attachment")
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/projects/%d/files/%d", project.ID, file.ID)).AssertOK()

	c.ActingAs(staff).Upload(fmt.Sprintf("/projects/%d/comments", project.ID),
		url.Values{"body": {"Quote is lower than I said; don't tell them yet."}, "internal": {"true"}},
		webtest.File{Field: "files[]", Name: "margins.pdf", Content: pdf},
	).AssertRedirect(fmt.Sprintf("/projects/%d", project.ID))
	internal, err := model.Query[projects.File]().WhereEq("name", "margins.pdf").First(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(contact).Get(fmt.Sprintf("/portal/projects/%d/files/%d", project.ID, internal.ID)).AssertNotFound()
	mails.AssertQueuedTimes[projects.MessageMail](0)

	c.ActingAs(staff).Post(fmt.Sprintf("/projects/%d/comments", project.ID), url.Values{"body": {"Thanks, got it."}}).
		AssertRedirect(fmt.Sprintf("/projects/%d", project.ID))
	mails.AssertQueued[projects.MessageMail](func(m projects.MessageMail, sent mail.QueuedEmail) bool {
		return m.Project == project.Name && m.Body == "Thanks, got it."
	})

	portal := tests.Page(c.ActingAs(contact).Get(fmt.Sprintf("/portal/projects/%d", project.ID)), "Projects/Portal/Show")
	if comments := portal.Prop[[]any]("comments"); len(comments) != 2 {
		t.Errorf("client sees %d comments, want 2 without the internal note", len(comments))
	}
	staffView := tests.Page(c.ActingAs(staff).Get(fmt.Sprintf("/projects/%d", project.ID)), "Projects/Show")
	if comments := staffView.Prop[[]any]("comments"); len(comments) != 3 {
		t.Errorf("staff see %d comments, want 3", len(comments))
	}

	c.ActingAs(contact).Post(fmt.Sprintf("/portal/projects/%d/comments", project.ID), url.Values{"body": {""}}).AssertInvalid("body")

	other := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(other).Get(fmt.Sprintf("/portal/projects/%d", project.ID)).AssertNotFound()
	c.ActingAs(other).Get(fmt.Sprintf("/portal/projects/%d/files/%d", project.ID, file.ID)).AssertNotFound()
	c.ActingAs(other).Post(fmt.Sprintf("/portal/projects/%d/comments", project.ID), url.Values{"body": {"Hi"}}).AssertNotFound()
}
