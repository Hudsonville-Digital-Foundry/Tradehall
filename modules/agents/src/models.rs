use laravel::db::Json;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use tradehall_core::models::{Client, User};

/// A tool an agent may use, and whether a person approves each use first. Only tools that change
/// something can need approval.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct AgentTool {
    pub name: String,
    #[serde(default)]
    pub approval: bool,
}

/// An AI agent: instructions, the tools it may use, and what starts it. It works as its own staff
/// account, so its role caps what any of its tools can do, and everything it does is recorded
/// under its name.
#[model]
pub struct Agent {
    pub id: i64,
    pub name: String,
    pub description: Option<String>,
    pub user_id: i64,
    pub model: String,
    pub effort: String,
    pub instructions: String,
    pub tools: Json<Vec<AgentTool>>,
    pub signals: Json<Vec<String>>,
    pub intake_key: Option<String>,
    #[default]
    pub active: bool,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
}

impl Agent {
    pub fn tool(&self, name: &str) -> Option<&AgentTool> {
        self.tools.0.iter().find(|tool| tool.name == name)
    }

    pub fn listens_for(&self, key: &str) -> bool {
        self.signals.0.iter().any(|signal| signal == key)
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Trigger {
    Manual,
    Signal,
    Intake,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RunStatus {
    Queued,
    Running,
    Completed,
    Failed,
}

#[model]
pub struct AgentRun {
    pub id: i64,
    pub agent_id: i64,
    pub trigger: Trigger,
    pub signal_key: Option<String>,
    pub client_id: Option<i64>,
    pub started_by: Option<i64>,
    pub input: String,
    #[default]
    pub status: RunStatus,
    /// The conversation with Claude, as the Messages API takes it.
    pub transcript: Value,
    pub output: Option<String>,
    pub error: Option<String>,
    #[default]
    pub input_tokens: i32,
    #[default]
    pub output_tokens: i32,
    pub started_at: Option<Timestamp>,
    pub finished_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub agent: BelongsTo<Agent>,
    #[belongs_to]
    pub client: BelongsTo<Option<Client>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ActionStatus {
    Pending,
    Done,
    Rejected,
    Failed,
}

/// A tool call an agent wanted to make that waits for a person.
#[model]
pub struct AgentAction {
    pub id: i64,
    pub agent_run_id: i64,
    pub agent_id: i64,
    pub tool: String,
    pub arguments: Value,
    #[default]
    pub status: ActionStatus,
    pub result: Option<Value>,
    pub decided_by: Option<i64>,
    pub decided_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub agent: BelongsTo<Agent>,
}
