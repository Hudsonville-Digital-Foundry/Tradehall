package projects

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	return []tools.Tool{
		{
			Name: "projects_list", Module: "projects", Title: "List projects",
			Description: "List client projects, by due date. Filter by client or status (active or completed).",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id": map[string]any{"type": "integer"},
					"status":    map[string]any{"type": "string", "enum": []string{"active", "completed"}},
				},
			},
			Permission: viewProjects, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "projects_get", Module: "projects", Title: "Get a project",
			Description: "A project with its task board and milestones, including internal tasks the client can't " +
				"see.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"project_id": map[string]any{"type": "integer"}},
				"required":   []string{"project_id"},
			},
			Permission: viewProjects, Effect: tools.Read, Run: getTool,
		},
		{
			Name: "projects_add_task", Module: "projects", Title: "Add a task",
			Description: "Add a task to a project's board. Tasks are visible to the client unless internal is true.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":  map[string]any{"type": "integer"},
					"title":       map[string]any{"type": "string"},
					"assignee_id": map[string]any{"type": "integer"},
					"due_on":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"internal":    map[string]any{"type": "boolean", "default": false},
				},
				"required": []string{"project_id", "title"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: addTaskTool,
		},
		{
			Name: "projects_move_task", Module: "projects", Title: "Move a task",
			Description: "Move a task to todo, doing, or done.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id": map[string]any{"type": "integer"},
					"status":  map[string]any{"type": "string", "enum": taskStatuses},
				},
				"required": []string{"task_id", "status"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: moveTaskTool,
		},
		{
			Name: "projects_create", Module: "projects", Title: "Start a project",
			Description: "Start a project for a client. The client doesn't see it in the portal until " +
				"projects_update turns portal_visible on.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"client_id":   map[string]any{"type": "integer"},
					"name":        map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"due_on":      map[string]any{"type": "string", "description": "YYYY-MM-DD"},
				},
				"required": []string{"client_id", "name"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: createTool,
		},
		{
			Name: "projects_update", Module: "projects", Title: "Update a project",
			Description: "Mark a project active or completed, and choose what the client sees of it in the portal: " +
				"the project itself, its task board, and its milestones. Leave out what shouldn't change.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id":        map[string]any{"type": "integer"},
					"status":            map[string]any{"type": "string", "enum": []string{"active", "completed"}},
					"portal_visible":    map[string]any{"type": "boolean"},
					"portal_tasks":      map[string]any{"type": "boolean"},
					"portal_milestones": map[string]any{"type": "boolean"},
				},
				"required": []string{"project_id"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: updateTool,
		},
		{
			Name: "projects_add_milestone", Module: "projects", Title: "Add a milestone",
			Description: "Add a milestone to a project. When it's completed, its amount goes to the client's " +
				"unbilled work for the next invoice. Use 0 for a milestone that isn't billed.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "integer"},
					"name":       map[string]any{"type": "string"},
					"amount":     map[string]any{"type": "string", "description": "Fee in dollars, such as 1500.00."},
					"due_on":     map[string]any{"type": "string", "description": "YYYY-MM-DD"},
				},
				"required": []string{"project_id", "name", "amount"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: addMilestoneTool,
		},
		{
			Name: "projects_complete_milestone", Module: "projects", Title: "Complete a milestone",
			Description: "Mark a milestone complete. Its fee goes to the client's unbilled work, and the client " +
				"sees the milestone completed on their portal home. Nothing is emailed or invoiced yet.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"milestone_id": map[string]any{"type": "integer"}},
				"required":   []string{"milestone_id"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: completeMilestoneTool,
		},
		{
			Name: "projects_add_comment", Module: "projects", Title: "Comment on a project",
			Description: "Post to a project's discussion. When the project is visible in the portal, the client's " +
				"contacts are emailed the message, so confirm the wording with the user first. Set internal to " +
				"true for a note only staff see, which emails no one.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"project_id": map[string]any{"type": "integer"},
					"body":       map[string]any{"type": "string"},
					"internal":   map[string]any{"type": "boolean", "default": false},
				},
				"required": []string{"project_id", "body"},
			},
			Permission: manageProjects, Effect: tools.Write, Run: commentTool,
		},
	}
}

type filter struct {
	ClientID *int64         `json:"client_id"`
	Status   *ProjectStatus `json:"status"`
}

func listTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[filter](call)
	if err != nil {
		return nil, err
	}

	visible, err := visibleProjects(ctx, call.User, viewProjects)
	if err != nil {
		return nil, err
	}
	query := model.Query[Project]().Scope(visible).With("client").OrderBy("due_on")
	if input.ClientID != nil {
		query = query.WhereEq("client_id", *input.ClientID)
	}
	if input.Status != nil {
		if *input.Status != Active && *input.Status != Completed {
			return nil, tools.InvalidInput("status must be active or completed.")
		}
		query = query.WhereEq("status", *input.Status)
	}

	projects, err := query.Limit(100).Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"projects": projects}, nil
}

type projectID struct {
	ProjectID int64 `json:"project_id"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[projectID](call)
	if err != nil {
		return nil, err
	}
	project, err := findProject(ctx, call.User, input.ProjectID, viewProjects)
	if err != nil {
		return nil, err
	}

	tasks, err := model.Query[Task]().WhereEq("project_id", project.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	milestones, err := model.Query[Milestone]().WhereEq("project_id", project.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	comments, err := discussion(ctx, project.ID, true)
	if err != nil {
		return nil, err
	}

	return map[string]any{"project": project, "tasks": tasks, "milestones": milestones, "comments": comments}, nil
}

type newTask struct {
	ProjectID  int64      `json:"project_id"`
	Title      string     `json:"title"`
	AssigneeID *int64     `json:"assignee_id"`
	DueOn      *date.Date `json:"due_on"`
	Internal   bool       `json:"internal"`
}

func addTaskTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newTask](call)
	if err != nil {
		return nil, err
	}
	project, err := findProject(ctx, call.User, input.ProjectID, manageProjects)
	if err != nil {
		return nil, err
	}

	task := Task{
		ProjectID:       project.ID,
		Title:           input.Title,
		AssigneeID:      input.AssigneeID,
		DueOn:           input.DueOn,
		VisibleToClient: !input.Internal,
	}
	if err := AddTask(ctx, &task); err != nil {
		return nil, err
	}

	return map[string]any{"task": task}, nil
}

type move struct {
	TaskID int64      `json:"task_id"`
	Status TaskStatus `json:"status"`
}

func moveTaskTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[move](call)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(taskStatuses, input.Status) {
		return nil, tools.InvalidInput("status must be todo, doing, or done.")
	}

	task, err := model.Find[Task](ctx, input.TaskID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("task")
	} else if err != nil {
		return nil, err
	}
	if _, err := findProject(ctx, call.User, task.ProjectID, manageProjects); err != nil {
		return nil, tools.NotFound("task")
	}

	if err := MoveTask(ctx, &task, input.Status); err != nil {
		return nil, err
	}

	return map[string]any{"task": task}, nil
}

type newProject struct {
	ClientID    int64      `json:"client_id"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	DueOn       *date.Date `json:"due_on"`
}

func createTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newProject](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Name) == "" {
		return nil, tools.InvalidInput("A project needs a name.")
	}
	if _, err := model.Find[models.Client](ctx, input.ClientID); db.IsNotFound(err) {
		return nil, tools.NotFound("client")
	} else if err != nil {
		return nil, err
	}
	if allowed, err := access.MayUseForClient(ctx, call.User, manageProjects, input.ClientID); err != nil {
		return nil, err
	} else if !allowed {
		return nil, tools.NotFound("client")
	}

	project := Project{ClientID: input.ClientID, Name: strings.TrimSpace(input.Name), Description: input.Description, DueOn: input.DueOn}
	if err := CreateProject(ctx, &project); err != nil {
		return nil, err
	}

	return map[string]any{"project": project}, nil
}

type projectChanges struct {
	ProjectID        int64          `json:"project_id"`
	Status           *ProjectStatus `json:"status"`
	PortalVisible    *bool          `json:"portal_visible"`
	PortalTasks      *bool          `json:"portal_tasks"`
	PortalMilestones *bool          `json:"portal_milestones"`
}

func updateTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[projectChanges](call)
	if err != nil {
		return nil, err
	}
	if input.Status != nil && *input.Status != Active && *input.Status != Completed {
		return nil, tools.InvalidInput("status must be active or completed.")
	}
	project, err := findProject(ctx, call.User, input.ProjectID, manageProjects)
	if err != nil {
		return nil, err
	}

	if input.PortalVisible != nil || input.PortalTasks != nil || input.PortalMilestones != nil {
		portal := Portal{Visible: project.PortalVisible, Tasks: project.PortalTasks, Milestones: project.PortalMilestones}
		if input.PortalVisible != nil {
			portal.Visible = *input.PortalVisible
		}
		if input.PortalTasks != nil {
			portal.Tasks = *input.PortalTasks
		}
		if input.PortalMilestones != nil {
			portal.Milestones = *input.PortalMilestones
		}
		if err := SetPortal(ctx, &project, portal); err != nil {
			return nil, err
		}
	}
	if input.Status != nil {
		if err := SetStatus(ctx, &project, *input.Status); err != nil {
			return nil, err
		}
	}

	return map[string]any{"project": project}, nil
}

type newMilestone struct {
	ProjectID int64           `json:"project_id"`
	Name      string          `json:"name"`
	Amount    numeric.Decimal `json:"amount"`
	DueOn     *date.Date      `json:"due_on"`
}

func addMilestoneTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newMilestone](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Name) == "" {
		return nil, tools.InvalidInput("A milestone needs a name.")
	}
	if input.Amount.Sign() < 0 {
		return nil, tools.InvalidInput("amount can't be negative.")
	}
	project, err := findProject(ctx, call.User, input.ProjectID, manageProjects)
	if err != nil {
		return nil, err
	}

	milestone := Milestone{ProjectID: project.ID, Name: strings.TrimSpace(input.Name), Amount: input.Amount.Round(2), DueOn: input.DueOn}
	if err := model.Create(ctx, &milestone); err != nil {
		return nil, err
	}

	return map[string]any{"milestone": milestone}, nil
}

type milestoneID struct {
	MilestoneID int64 `json:"milestone_id"`
}

func completeMilestoneTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[milestoneID](call)
	if err != nil {
		return nil, err
	}
	milestone, err := model.Find[Milestone](ctx, input.MilestoneID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("milestone")
	} else if err != nil {
		return nil, err
	}
	if _, err := findProject(ctx, call.User, milestone.ProjectID, manageProjects); err != nil {
		return nil, tools.NotFound("milestone")
	}
	if milestone.CompletedAt != nil {
		return nil, tools.InvalidInput("That milestone is already complete.")
	}

	if err := CompleteMilestone(ctx, &milestone, call.User); err != nil {
		return nil, err
	}

	return map[string]any{"milestone": milestone, "billed": milestone.BillableItemID != nil}, nil
}

type newComment struct {
	ProjectID int64  `json:"project_id"`
	Body      string `json:"body"`
	Internal  bool   `json:"internal"`
}

func commentTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[newComment](call)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Body) == "" {
		return nil, tools.InvalidInput("The comment is empty.")
	}
	project, err := findProject(ctx, call.User, input.ProjectID, manageProjects)
	if err != nil {
		return nil, err
	}

	comment, err := PostComment(ctx, project, *call.User, input.Body, input.Internal, nil)
	if err != nil {
		return nil, err
	}

	return map[string]any{"comment": comment, "emailed_client": !comment.Internal && project.PortalVisible}, nil
}
