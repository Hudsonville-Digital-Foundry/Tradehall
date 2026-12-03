//! Projects' dashboard widgets: tasks coming due, and the signed-in person's own tasks.

use std::collections::HashMap;

use laravel::prelude::*;
use tradehall_core::dashboard::{DashboardFuture, Item, List, Source, Stat, Tone, Widget};
use tradehall_core::models::User;

use crate::models::{Project, ProjectStatus, Task, TaskStatus};

pub fn sources() -> Vec<Source> {
    vec![Source {
        order: 30,
        permission: Some("projects.projects.view"),
        load: |user| -> DashboardFuture { Box::pin(load(user)) },
    }]
}

async fn load(user: User) -> laravel::Result<Vec<Widget>> {
    let today = laravel::now().date();
    let week_out = today.checked_add(7.days()).unwrap_or(today);

    let projects: HashMap<i64, Project> = Project::query()
        .filter(Project::status.eq(ProjectStatus::Active))
        .get()
        .await?
        .into_iter()
        .map(|project| (project.id, project))
        .collect();
    let open: Vec<Task> = Task::query()
        .filter(Task::status.ne(TaskStatus::Done))
        .order_by(Task::id)
        .get()
        .await?
        .into_iter()
        .filter(|task| projects.contains_key(&task.project_id))
        .collect();

    let due_soon = open
        .iter()
        .filter(|task| task.due_on.is_some_and(|due| due <= week_out))
        .count();
    let overdue = open
        .iter()
        .filter(|task| task.due_on.is_some_and(|due| due < today))
        .count();

    let mut mine: Vec<&Task> = open.iter().filter(|task| task.assignee_id == Some(user.id)).collect();
    // Dated tasks first, soonest first; undated ones after.
    mine.sort_by_key(|task| (task.due_on.is_none(), task.due_on));

    let items = mine
        .into_iter()
        .take(5)
        .map(|task| {
            let project = &projects[&task.project_id];
            let item = Item::new(
                task.title.clone(),
                project.name.clone(),
                format!("/projects/{}", project.id),
            );

            match task.due_on {
                Some(due) if due < today => item.badge("Overdue", Tone::Attention),
                Some(due) if due == today => item.badge("Due today", Tone::Attention),
                Some(due) => item.badge(format!("Due {}", due.strftime("%b %-d")), Tone::Neutral),
                None if task.status == TaskStatus::Doing => item.badge("In progress", Tone::Neutral),
                None => item,
            }
        })
        .collect();

    let active = projects.len();
    let detail = match overdue {
        0 => format!(
            "Across {active} active {}",
            if active == 1 { "project" } else { "projects" }
        ),
        n => format!("{n} overdue"),
    };

    Ok(vec![
        Stat::count("Tasks due this week", due_soon as u64)
            .detail(detail)
            .href("/projects")
            .attention_if(overdue > 0)
            .widget(),
        List::new("Your tasks", "No open tasks are assigned to you.", items)
            .href("/projects")
            .widget(),
    ])
}
