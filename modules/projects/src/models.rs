use laravel::model::{BelongsTo, HasMany, model};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};
use tradehall_core::models::{Client, User};

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ProjectStatus {
    Active,
    Completed,
}

#[model]
pub struct Project {
    pub id: i64,
    pub client_id: i64,
    pub name: String,
    pub description: Option<String>,
    #[default]
    pub status: ProjectStatus,
    pub due_on: Option<Date>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub client: BelongsTo<Client>,
    #[has_many]
    pub tasks: HasMany<Task>,
    #[has_many]
    pub milestones: HasMany<Milestone>,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum TaskStatus {
    Todo,
    Doing,
    Done,
}

#[model(table = "project_tasks")]
pub struct Task {
    pub id: i64,
    pub project_id: i64,
    pub title: String,
    #[default]
    pub status: TaskStatus,
    pub assignee_id: Option<i64>,
    pub due_on: Option<Date>,
    #[default]
    pub visible_to_client: bool,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to(foreign_key = "assignee_id")]
    pub assignee: BelongsTo<Option<User>>,
}

/// A deliverable with a fixed fee. Completing it hands the fee to invoicing.
#[model(table = "project_milestones")]
pub struct Milestone {
    pub id: i64,
    pub project_id: i64,
    pub name: String,
    #[default]
    pub amount: Decimal,
    pub due_on: Option<Date>,
    pub completed_at: Option<Timestamp>,
    pub billable_item_id: Option<i64>,
    pub paid_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
