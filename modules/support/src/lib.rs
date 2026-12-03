//! Support: tickets with threaded replies and internal notes, for staff and the client portal.

pub mod conversation;
pub mod dashboard;
pub mod events;
pub mod handlers;
pub mod listeners;
pub mod mail;
pub mod models;
pub mod tools;

use laravel::auth::Authenticate;
use laravel::config::{Config, Env, Section};
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use tradehall_core::{ClientTab, Manifest, Module, NavItem, Permission, SignalKind, Tool};

use crate::handlers::{client_tickets, portal, replies, tickets};

pub struct Support;

#[derive(Debug, Clone, Section)]
pub struct SupportConfig {
    /// Where client activity on unassigned tickets is emailed. Empty sends nothing.
    #[env("SUPPORT_NOTIFY_ADDRESS", default = "")]
    pub notify_address: String,
}

impl Module for Support {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "support",
            name: "Support",
            version: env!("CARGO_PKG_VERSION"),
            description: "Tickets, replies, and internal notes.",
        }
    }

    fn permissions(&self) -> Vec<Permission> {
        vec![
            Permission {
                key: "support.tickets.view",
                label: "View tickets",
            },
            Permission {
                key: "support.tickets.manage",
                label: "Reply to and update tickets",
            },
        ]
    }

    fn navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Tickets",
            href: "/tickets",
            permission: Some("support.tickets.view"),
        }]
    }

    fn portal_navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Support",
            href: "/portal/tickets",
            permission: None,
        }]
    }

    fn client_tabs(&self) -> Vec<ClientTab> {
        vec![ClientTab {
            label: "Tickets",
            path: "/clients/{client}/tickets",
            permission: Some("support.tickets.view"),
        }]
    }

    fn tools(&self) -> Vec<Tool> {
        tools::all()
    }

    fn dashboard(&self) -> Vec<tradehall_core::dashboard::Source> {
        dashboard::sources()
    }

    fn signals(&self) -> Vec<SignalKind> {
        vec![
            SignalKind {
                key: "support.ticket_opened",
                label: "A client opens a ticket",
            },
            SignalKind {
                key: "support.client_replied",
                label: "A client replies to a ticket",
            },
        ]
    }
}

impl ServiceProvider for Support {
    fn config(&self, config: &mut Config, env: &Env) {
        config.discover(env!("CARGO_CRATE_NAME"), env);
    }

    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));
        app.views().namespace("support", laravel::embed!("resources/views"));
        app.events().discover(env!("CARGO_CRATE_NAME"));

        app.routing().web(|route| {
            route.middleware(Authenticate).group(|route| {
                route.get("/tickets", tickets::index);
                route.get("/tickets/{ticket}", tickets::show);
                route.patch("/tickets/{ticket}", tickets::update);
                route.post("/tickets/{ticket}/replies", replies::store);

                route.get("/clients/{client}/tickets", client_tickets::index);

                route.get("/portal/tickets", portal::index);
                route.get("/portal/tickets/create", portal::create);
                route.post("/portal/tickets", portal::store);
                route.get("/portal/tickets/{ticket}", portal::show);
                route.post("/portal/tickets/{ticket}/replies", portal::reply);
            });
        });
    }
}
