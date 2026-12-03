//! Agents: AI workers configured in Tradehall that run on the Claude API.
//!
//! An agent is instructions, a set of tools from core and the installed modules, and what starts
//! it: a person, a signal a module sends (such as a client opening a ticket), or a post to its
//! public intake address. Each agent works as its own staff account, so its role caps what it can
//! do, and tools that change things can wait for a person to approve them.

pub mod claude;
pub mod dashboard;
pub mod handlers;
pub mod listeners;
pub mod models;
pub mod presets;
pub mod runner;

use laravel::auth::Authenticate;
use laravel::config::{Config, Env, Section};
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use laravel::http::middleware::{PreventRequestForgery, Throttle};
use tradehall_core::{Manifest, Module, NavItem, Permission};

use crate::handlers::{action_decisions, agents, intake, runs};

pub const PERMISSION: &str = "agents.manage";

pub struct Agents;

#[derive(Debug, Clone, Section)]
pub struct AgentsConfig {
    /// A Claude API key. Empty turns agents off.
    #[env("ANTHROPIC_API_KEY", default = "")]
    pub api_key: String,
    /// How many model turns one run may take before it stops.
    #[env("AGENTS_MAX_TURNS", default = 15)]
    pub max_turns: u32,
}

impl Module for Agents {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "agents",
            name: "Agents",
            version: env!("CARGO_PKG_VERSION"),
            description: "AI agents that triage support, take intake, and help with back-office work.",
        }
    }

    fn permissions(&self) -> Vec<Permission> {
        vec![Permission {
            key: PERMISSION,
            label: "Set up agents and approve their actions",
        }]
    }

    fn dashboard(&self) -> Vec<tradehall_core::dashboard::Source> {
        dashboard::sources()
    }

    fn navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Agents",
            href: "/agents",
            permission: Some(PERMISSION),
        }]
    }
}

impl ServiceProvider for Agents {
    fn config(&self, config: &mut Config, env: &Env) {
        config.discover(env!("CARGO_CRATE_NAME"), env);
    }

    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));
        app.discover(env!("CARGO_CRATE_NAME"));

        app.routing().web(|route| {
            route
                .post("/intake/{key}", intake::store)
                .without_middleware::<PreventRequestForgery>()
                .middleware(Throttle::per_minute(10));

            route.middleware(Authenticate).group(|route| {
                route.get("/agents", agents::index);
                route.get("/agents/create", agents::create);
                route.post("/agents", agents::store);
                route.get("/agents/runs/{run}", runs::show);
                route.post("/agents/actions/{action}/decision", action_decisions::store);
                route.get("/agents/{agent}", agents::show);
                route.get("/agents/{agent}/edit", agents::edit);
                route.put("/agents/{agent}", agents::update);
                route.post("/agents/{agent}/runs", runs::store);
            });
        });
    }
}
