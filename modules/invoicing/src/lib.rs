//! Invoicing: invoices, line items, payments, and turning other modules' billable work into
//! invoices.

pub mod billing;
pub mod dashboard;
pub mod events;
pub mod handlers;
pub mod listeners;
pub mod mail;
pub mod models;
pub mod recurring;
pub mod tools;

use laravel::auth::Authenticate;
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use tradehall_core::{ClientTab, Manifest, Module, NavItem, Permission, Tool};

use crate::handlers::{client_invoices, invoices, payments, portal, printable, recurring_invoices};

pub struct Invoicing;

impl Module for Invoicing {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "invoicing",
            name: "Invoicing",
            version: env!("CARGO_PKG_VERSION"),
            description: "Invoices, payments, and billing for other modules' work.",
        }
    }

    fn permissions(&self) -> Vec<Permission> {
        vec![
            Permission {
                key: "invoicing.invoices.view",
                label: "View invoices",
            },
            Permission {
                key: "invoicing.invoices.manage",
                label: "Create invoices and record payments",
            },
        ]
    }

    fn navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Invoices",
            href: "/invoices",
            permission: Some("invoicing.invoices.view"),
        }]
    }

    fn portal_navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Invoices",
            href: "/portal/invoices",
            permission: None,
        }]
    }

    fn client_tabs(&self) -> Vec<ClientTab> {
        vec![ClientTab {
            label: "Invoices",
            path: "/clients/{client}/invoices",
            permission: Some("invoicing.invoices.view"),
        }]
    }

    fn dashboard(&self) -> Vec<tradehall_core::dashboard::Source> {
        dashboard::sources()
    }

    fn tools(&self) -> Vec<Tool> {
        tools::all()
    }
}

impl ServiceProvider for Invoicing {
    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));
        app.views().namespace("invoicing", laravel::embed!("resources/views"));
        app.discover(env!("CARGO_CRATE_NAME"));
        app.schedule()
            .command("invoicing:recur")
            .daily_at("06:00")
            .without_overlapping();

        app.routing().web(|route| {
            route.middleware(Authenticate).group(|route| {
                route.get("/invoices", invoices::index);
                route.get("/invoices/create", invoices::create);
                route.post("/invoices", invoices::store);
                route.get("/invoices/{invoice}", invoices::show);
                route.get("/invoices/{invoice}/print", printable::show);
                route.post("/invoices/{invoice}/payment", payments::store);

                route.get("/clients/{client}/invoices", client_invoices::index);
                route.post("/clients/{client}/invoices", client_invoices::store);
                route.get("/clients/{client}/recurring/create", recurring_invoices::create);
                route.post("/clients/{client}/recurring", recurring_invoices::store);
                route.delete("/recurring/{recurring_invoice}", recurring_invoices::destroy);

                route.get("/portal/invoices", portal::index);
                route.get("/portal/invoices/{invoice}", portal::show);
            });
        });
    }
}
