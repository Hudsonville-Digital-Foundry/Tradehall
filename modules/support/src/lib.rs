//! Support: tickets with threaded replies and internal notes, for staff and the client portal.

pub mod conversation;
pub mod handlers;
pub mod models;

use laravel::auth::Authenticate;
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use tradehall_core::{ClientTab, Manifest, Module, NavItem, Permission};

use crate::handlers::{client_tickets, portal, replies, tickets};

pub struct Support;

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
}

impl ServiceProvider for Support {
    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));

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
