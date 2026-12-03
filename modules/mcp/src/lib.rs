//! MCP: lets AI assistants such as Claude, Claude Code, or any other MCP client work in Tradehall
//! as a staff member, using the tools core and the installed modules offer.
//!
//! Clients that support OAuth (claude.ai connectors, for one) connect with just the `/mcp`
//! address and a consent screen. Clients that take a header use a personal token from
//! Settings, AI connections.

pub mod handlers;
pub mod models;
pub mod oauth;
pub mod protocol;
pub mod tokens;

use laravel::auth::Authenticate;
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use laravel::http::middleware::PreventRequestForgery;
use tradehall_core::{Manifest, Module, Permission, SettingsGroup, SettingsSection};

use crate::handlers::{authorization, connections, endpoint, metadata, registration};

/// Lets a staff member connect AI assistants that act with their permissions.
pub const PERMISSION: &str = "mcp.connect";

pub struct Mcp;

impl Module for Mcp {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "mcp",
            name: "MCP",
            version: env!("CARGO_PKG_VERSION"),
            description: "Connect AI assistants such as Claude over the Model Context Protocol.",
        }
    }

    fn permissions(&self) -> Vec<Permission> {
        vec![Permission {
            key: PERMISSION,
            label: "Connect AI assistants that act with your permissions",
        }]
    }

    fn settings(&self) -> Vec<SettingsSection> {
        vec![SettingsSection {
            label: "AI connections",
            href: "/settings/connections",
            description: "Connect Claude or another MCP client to work with your permissions.",
            group: SettingsGroup::Account,
            permission: Some(PERMISSION),
            staff_only: true,
        }]
    }
}

impl ServiceProvider for Mcp {
    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));

        app.routing().web(|route| {
            route
                .post("/mcp", endpoint::store)
                .without_middleware::<PreventRequestForgery>();
            route.get("/mcp", endpoint::unsupported);
            route
                .delete("/mcp", endpoint::unsupported)
                .without_middleware::<PreventRequestForgery>();

            route.get("/.well-known/oauth-protected-resource", metadata::protected_resource);
            route.get(
                "/.well-known/oauth-protected-resource/mcp",
                metadata::protected_resource,
            );
            route.get(
                "/.well-known/oauth-authorization-server",
                metadata::authorization_server,
            );
            route
                .post("/oauth/register", registration::store)
                .without_middleware::<PreventRequestForgery>();
            route
                .post("/oauth/token", handlers::tokens::store)
                .without_middleware::<PreventRequestForgery>();

            route.middleware(Authenticate).group(|route| {
                route.get("/oauth/authorize", authorization::show);
                route.post("/oauth/authorize", authorization::store);

                route.get("/settings/connections", connections::index);
                route.post("/settings/connections", connections::store);
                route.delete("/settings/connections/{token}", connections::destroy);
            });
        });
    }
}
