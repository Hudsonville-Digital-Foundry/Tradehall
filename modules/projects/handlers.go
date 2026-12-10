package projects

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/fields"
	"tradehall/core/lists"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/modules/forms"
)

type CreateQuery struct {
	Client *int64 `json:"client"`
}

type NewProject struct {
	ClientID    int64      `json:"client_id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	DueOn       *date.Date `json:"due_on"`
}

func (f *NewProject) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ClientID, rule.Required, model.Exists[models.Client]()),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Description, rule.Max(5000)),
	)
}

type ProjectChanges struct {
	Status ProjectStatus `json:"status"`
}

func (f *ProjectChanges) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In(Active, Completed)))
}

type NewTask struct {
	Title      string     `json:"title"`
	AssigneeID *int64     `json:"assignee_id"`
	DueOn      *date.Date `json:"due_on"`
	Internal   bool       `json:"internal"`
}

func (f *NewTask) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.AssigneeID, model.Exists[models.User]()),
	)
}

type TaskChanges struct {
	Status TaskStatus `json:"status"`
}

func (f *TaskChanges) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In(taskStatuses...)))
}

type NewMilestone struct {
	Name   string          `json:"name"`
	Amount numeric.Decimal `json:"amount"`
	DueOn  *date.Date      `json:"due_on"`
}

func (f *NewMilestone) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Amount, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
	)
}

func index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewProjects); err != nil {
		return web.Fail(err)
	}

	custom := fields.ListFrom(r.URL.Query())
	visible, err := visibleProjects(r, user, viewProjects)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := access.ScopeClients(r, user, viewProjects)
	if err != nil {
		return web.Fail(err)
	}
	client, err := lists.ClientFilter[Project](r, clients, "projects.client_id")
	if err != nil {
		return web.Fail(err)
	}
	status := lists.Is[Project]("status", "Status", "projects.status", lists.Options(string(Active), string(Completed))...)
	status.Options = append(status.Options, lists.Option{Value: "", Label: "All"})
	status.Default, status.Tabs = string(Active), true
	query, err := fields.Apply(r, model.Query[Project]().Scope(visible).With("client"), "project", custom)
	if err != nil {
		return web.Fail(err)
	}
	projects, list, err := lists.Get(r, query, lists.Spec[Project]{
		SearchPlaceholder: "Find a project or client",
		Search: func(q *model.Builder[Project], pattern string) *model.Builder[Project] {
			return lists.OrClientNamed(q.WhereLike("projects.name", pattern, false), "projects.client_id", pattern)
		},
		Sorts: map[string]string{
			"name": "lower(projects.name)", "client": lists.ClientName("projects.client_id"),
			"due": "projects.due_on", "created": "projects.created_at",
		},
		Sort: "created", Direction: "desc", Tiebreak: "projects.id",
		Filters: []lists.Filter[Project]{status, client},
	})
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.ListPageFor(r, "project", custom, fields.IDs(projects, func(p Project) int64 { return p.ID }))
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Index", inertia.Props{
		"projects":      projects,
		"list":          list,
		"custom_fields": customFields,
		"can_manage":    canManage,
	})
}

func create(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	query, err := r.Query[CreateQuery]()
	if err != nil {
		return web.Fail(err)
	}
	choices, err := access.ScopeClients(r, models.CurrentUser(r), manageProjects)
	if err != nil {
		return web.Fail(err)
	}
	clients, err := model.Query[models.Client]().Scope(choices).Scope(models.Unarchived).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Create", inertia.Props{"clients": clients, "client_id": query.Client})
}

func store(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[NewProject]()
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, models.CurrentUser(r), manageProjects, input.ClientID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Invalid("client_id", "Pick a client you look after.")
	}

	project := Project{ClientID: input.ClientID, Name: input.Name, Description: input.Description, DueOn: input.DueOn}
	if err := CreateProject(r, &project); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(projectPath(project))
}

func show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, viewProjects)
	if err != nil {
		return web.Fail(err)
	}
	client, err := model.Find[models.Client](r, project.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	tasks, err := model.Query[Task]().With("assignee").WhereEq("project_id", project.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	milestones, err := model.Query[Milestone]().WhereEq("project_id", project.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	staff, err := model.Query[models.User]().WhereNull("client_id").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := access.Allows(r, user, manageProjects, projectRecord(project))
	if err != nil {
		return web.Fail(err)
	}
	customFields, err := fields.PanelFor(r, user, "project", project.ID)
	if err != nil {
		return web.Fail(err)
	}
	comments, err := discussion(r, project.ID, true)
	if err != nil {
		return web.Fail(err)
	}
	requests, err := forms.ForRecord(r, "project", project.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Show", inertia.Props{
		"comments":         comments,
		"form_requests":    requests,
		"project":          project,
		"description_html": markdown.NoteOf(project.Description),
		"client":           client,
		"tasks":            tasks,
		"milestones":       milestones,
		"staff":            staff,
		"today":            date.Of(date.Now(r)),
		"can_manage":       canManage,
		"custom_fields":    customFields,
	})
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[ProjectChanges]()
	if err != nil {
		return web.Fail(err)
	}
	if err := SetStatus(r, &project, input.Status); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func storeTask(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NewTask]()
	if err != nil {
		return web.Fail(err)
	}

	task := Task{
		ProjectID:       project.ID,
		Title:           input.Title,
		AssigneeID:      input.AssigneeID,
		DueOn:           input.DueOn,
		VisibleToClient: !input.Internal,
	}
	if err := AddTask(r, &task); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(projectPath(project))
}

func updateTask(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	task, err := model.FromRoute[Task](r, "task")
	if err != nil {
		return web.Fail(err)
	}
	if err := authorizeProjectID(r, manageProjects, task.ProjectID); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[TaskChanges]()
	if err != nil {
		return web.Fail(err)
	}
	if err := MoveTask(r, &task, input.Status); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(projectPath(Project{ID: task.ProjectID}))
}

func storeMilestone(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageProjects); err != nil {
		return web.Fail(err)
	}

	project, err := staffProject(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[NewMilestone]()
	if err != nil {
		return web.Fail(err)
	}

	milestone := Milestone{ProjectID: project.ID, Name: input.Name, Amount: input.Amount, DueOn: input.DueOn}
	if err := model.Create(r, &milestone); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(projectPath(project))
}

// completeMilestone sends the milestone's fee to the client's unbilled work.
func completeMilestone(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageProjects); err != nil {
		return web.Fail(err)
	}

	milestone, err := model.FromRoute[Milestone](r, "milestone")
	if err != nil {
		return web.Fail(err)
	}
	if err := authorizeProjectID(r, manageProjects, milestone.ProjectID); err != nil {
		return web.Fail(err)
	}
	if err := CompleteMilestone(r, &milestone, user); err != nil {
		return web.Fail(err)
	}

	if milestone.BillableItemID != nil {
		inertia.Flash(r, "toast", "Milestone completed and sent to billing.")
	}

	return web.Redirect(projectPath(Project{ID: milestone.ProjectID}))
}

// clientIndex is the Projects tab on a client's page.
func clientIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewProjects); err != nil {
		return web.Fail(err)
	}

	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if allowed, err := access.MayUseForClient(r, user, viewProjects, client.ID); err != nil {
		return web.Fail(err)
	} else if !allowed {
		return web.Fail(&web.Error{Status: 404})
	}
	visible, err := visibleProjects(r, user, viewProjects)
	if err != nil {
		return web.Fail(err)
	}
	projects, err := model.Query[Project]().Scope(visible).WhereEq("client_id", client.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageProjects)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/ClientTab", inertia.Props{"client": client, "projects": projects, "can_manage": canManage})
}

func portalIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if _, ok, err := access.PortalClient(r, user, portalProjects); err != nil {
		return web.Fail(err)
	} else if !ok {
		return web.Abort(http.StatusNotFound)
	}

	visible, err := visibleProjects(r, user, portalProjects)
	if err != nil {
		return web.Fail(err)
	}
	projects, err := model.Query[Project]().
		Scope(visible).
		WhereEq("portal_visible", true).
		OrderBy("status").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Portal/Index", inertia.Props{"projects": projects})
}

// portalShow is what the client sees of a project: the parts staff share, the tasks that aren't
// internal, and the discussion without internal notes.
func portalShow(r *web.Request) *web.Response {
	project, failed := portalProject(r, models.CurrentUser(r))
	if failed != nil {
		return failed
	}

	tasks := []Task{}
	if project.PortalTasks {
		found, err := model.Query[Task]().WhereEq("project_id", project.ID).WhereEq("visible_to_client", true).OrderBy("id").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		tasks = found
	}
	milestones := []Milestone{}
	if project.PortalMilestones {
		found, err := model.Query[Milestone]().WhereEq("project_id", project.ID).OrderBy("id").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		milestones = found
	}
	comments, err := discussion(r, project.ID, false)
	if err != nil {
		return web.Fail(err)
	}
	requests, err := forms.ForRecord(r, "project", project.ID)
	if err != nil {
		return web.Fail(err)
	}

	customFields, err := fields.PortalPanelFor(r, "project", project.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Portal/Show", inertia.Props{
		"project":          project,
		"description_html": markdown.NoteOf(project.Description),
		"comments":         comments,
		"form_requests":    requests,
		"tasks":            tasks,
		"milestones":       milestones,
		"custom_fields":    customFields,
	})
}
