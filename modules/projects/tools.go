package projects

import (
	"context"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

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

	query := model.Query[Project]().With("client").OrderBy("due_on")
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

func findProject(ctx context.Context, id int64) (Project, error) {
	project, err := model.Find[Project](ctx, id)
	if db.IsNotFound(err) {
		return project, tools.NotFound("project")
	}

	return project, err
}

type projectID struct {
	ProjectID int64 `json:"project_id"`
}

func getTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[projectID](call)
	if err != nil {
		return nil, err
	}
	project, err := findProject(ctx, input.ProjectID)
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

	return map[string]any{"project": project, "tasks": tasks, "milestones": milestones}, nil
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
	project, err := findProject(ctx, input.ProjectID)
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
	if err := model.Create(ctx, &task); err != nil {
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

	if err := MoveTask(ctx, &task, input.Status); err != nil {
		return nil, err
	}

	return map[string]any{"task": task}, nil
}
