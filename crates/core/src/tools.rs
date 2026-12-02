//! Tools: the actions Tradehall offers to AI agents and MCP clients.
//!
//! Core and every module contribute tools through [`Module::tools`](crate::Module::tools). The
//! same list backs the MCP endpoint, which lets an assistant like Claude work in Tradehall as the
//! signed-in staff member, and the built-in agents, which work as their own staff account. A tool
//! runs only for a user holding its permission, so an agent or connection can never do more than
//! the person or role behind it.

use std::fmt;
use std::future::Future;
use std::pin::Pin;

use serde::Serialize;
use serde::de::DeserializeOwned;
use serde_json::{Value, json};

use crate::models::User;

pub type ToolFuture = Pin<Box<dyn Future<Output = Result<Value, ToolError>> + Send>>;

/// Whether a tool only reads, or changes something. Agents can be told to ask a person before
/// running any tool that changes something.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Effect {
    Read,
    Write,
}

#[derive(Clone)]
pub struct Tool {
    /// Unique across Tradehall, prefixed with the module's ID, in `snake_case` (letters, digits,
    /// and underscores) so every MCP client and the Claude API accept it.
    pub name: &'static str,
    pub module: &'static str,
    pub title: &'static str,
    /// What the tool does and when to use it, written for the model that will call it.
    pub description: &'static str,
    /// A JSON Schema for the tool's arguments.
    pub input_schema: fn() -> Value,
    /// The permission a user needs to run the tool. `None` lets any staff member run it.
    pub permission: Option<&'static str>,
    pub effect: Effect,
    pub run: fn(Invocation) -> ToolFuture,
}

impl fmt::Debug for Tool {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("Tool").field("name", &self.name).finish_non_exhaustive()
    }
}

/// A tool's description as clients see it.
#[derive(Clone, Debug, Serialize)]
pub struct ToolSummary {
    pub name: &'static str,
    pub module: &'static str,
    pub title: &'static str,
    pub description: &'static str,
    pub effect: Effect,
}

impl Tool {
    pub fn summary(&self) -> ToolSummary {
        ToolSummary {
            name: self.name,
            module: self.module,
            title: self.title,
            description: self.description,
            effect: self.effect,
        }
    }
}

/// One call of a tool: who is calling, and with what.
pub struct Invocation {
    pub user: User,
    pub arguments: Value,
}

impl Invocation {
    /// The arguments as `T`, or an error the model can read and correct.
    pub fn input<T: DeserializeOwned>(&self) -> Result<T, ToolError> {
        let arguments = if self.arguments.is_null() {
            json!({})
        } else {
            self.arguments.clone()
        };

        serde_json::from_value(arguments).map_err(|error| ToolError::InvalidInput(error.to_string()))
    }
}

/// A failure the caller sees as a tool error rather than a protocol error, so a model can adjust
/// and try again.
#[derive(Debug)]
pub enum ToolError {
    UnknownTool(String),
    InvalidInput(String),
    Denied(String),
    NotFound(String),
    Failed(String),
}

impl fmt::Display for ToolError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::UnknownTool(name) => write!(f, "There is no tool named {name}."),
            Self::InvalidInput(message) => write!(f, "The arguments are invalid: {message}"),
            Self::Denied(message) | Self::NotFound(message) | Self::Failed(message) => f.write_str(message),
        }
    }
}

impl From<laravel::Error> for ToolError {
    fn from(error: laravel::Error) -> Self {
        Self::Failed(error.to_string())
    }
}

/// Turns any serializable value into a tool's result.
pub fn output(value: impl Serialize) -> Result<Value, ToolError> {
    serde_json::to_value(value).map_err(|error| ToolError::Failed(error.to_string()))
}

pub fn not_found(what: &str) -> ToolError {
    ToolError::NotFound(format!("No {what} matches that ID."))
}

/// Reads an amount the model may send as a number or a string, such as `45` or `"45.00"`.
pub fn decimal(value: &Value, field: &str) -> Result<laravel::numeric::Decimal, ToolError> {
    let text = match value {
        Value::String(text) => text.trim().to_owned(),
        Value::Number(number) => number.to_string(),
        _ => return Err(ToolError::InvalidInput(format!("{field} must be a number."))),
    };

    text.parse()
        .map_err(|_| ToolError::InvalidInput(format!("{field} must be a number, not {text}.")))
}

/// Reads an optional `YYYY-MM-DD` date.
pub fn date(value: Option<&str>, field: &str) -> Result<Option<laravel::time::civil::Date>, ToolError> {
    value
        .map(|text| {
            text.parse()
                .map_err(|_| ToolError::InvalidInput(format!("{field} must be a date like 2026-12-31.")))
        })
        .transpose()
}

pub fn days_after(date: laravel::time::civil::Date, days: i64) -> Result<laravel::time::civil::Date, ToolError> {
    use laravel::prelude::*;

    date.checked_add(days.days())
        .map_err(|error| ToolError::InvalidInput(error.to_string()))
}
