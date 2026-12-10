package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/eventtest"
	"go.laravel.com/model"

	"tradehall/core/catalog"
	"tradehall/modules/projects"
	"tradehall/tests"
)

func TestProjectWorkFiresAutomationEvents(t *testing.T) {
	c := tests.New(t)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	client := tests.Client(c)
	manager := tests.StaffWith(c, "projects.projects.manage", "projects.projects.view")

	c.ActingAs(manager).PostJSON("/projects", map[string]any{"client_id": client.ID, "name": "Office network refresh"}).AssertRedirectContains("/projects/")
	events.AssertDispatched(func(e catalog.Event) bool {
		project, _ := e.Data["project"].(*projects.Project)
		return e.Key == "projects.project_created" && *e.ClientID == client.ID && project != nil && project.Name == "Office network refresh"
	})
	project, err := model.Query[projects.Project]().WhereEq("client_id", client.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(manager).PostJSON(fmt.Sprintf("/projects/%d/tasks", project.ID), map[string]any{"title": "Mount access points"}).AssertRedirectContains("/projects/")
	events.AssertDispatched(func(e catalog.Event) bool {
		task, _ := e.Data["task"].(projects.Task)
		return e.Key == "projects.task_added" && task.Title == "Mount access points"
	})
	task, err := model.Query[projects.Task]().WhereEq("project_id", project.ID).First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	c.ActingAs(manager).PatchJSON(fmt.Sprintf("/tasks/%d", task.ID), map[string]any{"status": "doing"}).AssertRedirectContains("/projects/")
	events.AssertDispatched(func(e catalog.Event) bool {
		return e.Key == "projects.task_moved" && e.Data["from"] == projects.Todo && e.Data["to"] == projects.Doing
	})
	before := len(events.Dispatched[catalog.Event]())
	c.ActingAs(manager).PatchJSON(fmt.Sprintf("/tasks/%d", task.ID), map[string]any{"status": "doing"}).AssertRedirectContains("/projects/")
	if after := len(events.Dispatched[catalog.Event]()); after != before {
		t.Errorf("leaving a task where it was fired %d events", after-before)
	}

	milestone := projects.Milestone{ProjectID: project.ID, Name: "Wiring done"}
	if err := model.Create(c.Context(), &milestone); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(manager).Post(fmt.Sprintf("/milestones/%d/completion", milestone.ID), nil).AssertRedirectContains("/projects/")
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "projects.milestone_completed" })

	c.ActingAs(manager).From(fmt.Sprintf("/projects/%d", project.ID)).PatchJSON(fmt.Sprintf("/projects/%d", project.ID), map[string]any{"status": "completed"}).AssertRedirectContains("/projects/")
	events.AssertDispatched(func(e catalog.Event) bool { return e.Key == "projects.project_completed" })
}

func TestLoggingTimeFiresAnAutomationEvent(t *testing.T) {
	c := tests.New(t)
	events := eventtest.New(c, eventtest.Only(catalog.Event{}))
	client := tests.Client(c)
	tech := tests.StaffWith(c, "timesheets.time.log")

	c.ActingAs(tech).PostJSON(fmt.Sprintf("/clients/%d/time", client.ID), map[string]any{
		"worked_on": "2026-12-04", "hours": "1.5", "description": "Replaced the front desk switch",
	}).AssertRedirectContains("/")

	events.AssertDispatched(func(e catalog.Event) bool {
		user, _ := e.Data["user"].(map[string]any)
		return e.Key == "timesheets.time_logged" && *e.ClientID == client.ID && user["id"] == tech.ID
	})
}
