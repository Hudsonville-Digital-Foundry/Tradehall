//! Projects' tools for agents and MCP clients.

use laravel::model::create;
use serde::Deserialize;
use serde_json::{Value, json};
use tradehall_core::tools::{self, Effect, Invocation, Tool, ToolError, not_found, output};

use crate::delivery;
use crate::models::{Milestone, Project, ProjectStatus, Task, TaskStatus};

pub fn all() -> Vec<Tool> {
    vec![
        Tool {
            name: "projects_list",
            module: "projects",
            title: "List projects",
            description: "List client projects, by due date. Filter by client or status (active or completed).",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "client_id": { "type": "integer" },
                        "status": { "type": "string", "enum": ["active", "completed"] }
                    }
                })
            },
            permission: Some("projects.projects.view"),
            effect: Effect::Read,
            run: |call| Box::pin(list(call)),
        },
        Tool {
            name: "projects_get",
            module: "projects",
            title: "Get a project",
            description: "A project with its task board and milestones, including internal tasks the client can't \
                          see.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": { "project_id": { "type": "integer" } },
                    "required": ["project_id"]
                })
            },
            permission: Some("projects.projects.view"),
            effect: Effect::Read,
            run: |call| Box::pin(get(call)),
        },
        Tool {
            name: "projects_add_task",
            module: "projects",
            title: "Add a task",
            description: "Add a task to a project's board. Tasks are visible to the client unless internal is true.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "project_id": { "type": "integer" },
                        "title": { "type": "string" },
                        "assignee_id": { "type": "integer" },
                        "due_on": { "type": "string", "description": "YYYY-MM-DD" },
                        "internal": { "type": "boolean", "default": false }
                    },
                    "required": ["project_id", "title"]
                })
            },
            permission: Some("projects.projects.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(add_task(call)),
        },
        Tool {
            name: "projects_move_task",
            module: "projects",
            title: "Move a task",
            description: "Move a task to todo, doing, or done.",
            input_schema: || {
                json!({
                    "type": "object",
                    "properties": {
                        "task_id": { "type": "integer" },
                        "status": { "type": "string", "enum": ["todo", "doing", "done"] }
                    },
                    "required": ["task_id", "status"]
                })
            },
            permission: Some("projects.projects.manage"),
            effect: Effect::Write,
            run: |call| Box::pin(move_task(call)),
        },
    ]
}

#[derive(Deserialize)]
struct Filter {
    client_id: Option<i64>,
    status: Option<ProjectStatus>,
}

async fn list(call: Invocation) -> Result<Value, ToolError> {
    let input: Filter = call.input()?;
    let mut query = Project::query().with(Project::client).order_by(Project::due_on);

    if let Some(client_id) = input.client_id {
        query = query.filter(Project::client_id.eq(client_id));
    }

    if let Some(status) = input.status {
        query = query.filter(Project::status.eq(status));
    }

    output(json!({ "projects": query.limit(100).get().await? }))
}

#[derive(Deserialize)]
struct ProjectId {
    project_id: i64,
}

async fn get(call: Invocation) -> Result<Value, ToolError> {
    let input: ProjectId = call.input()?;
    let project = Project::find(input.project_id)
        .await?
        .ok_or_else(|| not_found("project"))?;
    let tasks = Task::query()
        .filter(Task::project_id.eq(project.id))
        .order_by(Task::id)
        .get()
        .await?;
    let milestones = Milestone::query()
        .filter(Milestone::project_id.eq(project.id))
        .order_by(Milestone::id)
        .get()
        .await?;

    output(json!({ "project": project, "tasks": tasks, "milestones": milestones }))
}

#[derive(Deserialize)]
struct NewTask {
    project_id: i64,
    title: String,
    assignee_id: Option<i64>,
    due_on: Option<String>,
    #[serde(default)]
    internal: bool,
}

async fn add_task(call: Invocation) -> Result<Value, ToolError> {
    let input: NewTask = call.input()?;
    let project = Project::find(input.project_id)
        .await?
        .ok_or_else(|| not_found("project"))?;

    let task = create!(Task {
        project_id: project.id,
        title: input.title,
        assignee_id: input.assignee_id,
        due_on: tools::date(input.due_on.as_deref(), "due_on")?,
        visible_to_client: !input.internal,
    })
    .await?;

    output(json!({ "task": task }))
}

#[derive(Deserialize)]
struct Move {
    task_id: i64,
    status: TaskStatus,
}

async fn move_task(call: Invocation) -> Result<Value, ToolError> {
    let input: Move = call.input()?;
    let mut task = Task::find(input.task_id).await?.ok_or_else(|| not_found("task"))?;

    delivery::move_task(&mut task, input.status).await?;

    output(json!({ "task": task }))
}
