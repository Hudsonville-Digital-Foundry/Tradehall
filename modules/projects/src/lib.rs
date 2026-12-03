//! Projects: client projects with a task board and fixed-fee milestones.
//!
//! Completing a milestone hands its fee to invoicing through `tradehall_core::billing`, and the
//! module listens for invoicing's `InvoicePaid` event to mark milestones paid. That is the pattern
//! for a module that reacts to another: depend on its crate for the event types, and never write
//! its tables.

pub mod dashboard;
pub mod delivery;
pub mod handlers;
pub mod listeners;
pub mod models;
pub mod tools;

use laravel::auth::Authenticate;
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use tradehall_core::{ClientTab, Manifest, Module, NavItem, Permission, Tool};

use crate::handlers::{client_projects, milestone_completions, milestones, portal, projects, tasks};

pub struct Projects;

impl Module for Projects {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "projects",
            name: "Projects",
            version: env!("CARGO_PKG_VERSION"),
            description: "Client projects with a task board and fixed-fee milestones.",
        }
    }

    fn permissions(&self) -> Vec<Permission> {
        vec![
            Permission {
                key: "projects.projects.view",
                label: "View projects",
            },
            Permission {
                key: "projects.projects.manage",
                label: "Manage projects, tasks, and milestones",
            },
        ]
    }

    fn navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Projects",
            href: "/projects",
            permission: Some("projects.projects.view"),
        }]
    }

    fn portal_navigation(&self) -> Vec<NavItem> {
        vec![NavItem {
            label: "Projects",
            href: "/portal/projects",
            permission: None,
        }]
    }

    fn client_tabs(&self) -> Vec<ClientTab> {
        vec![ClientTab {
            label: "Projects",
            path: "/clients/{client}/projects",
            permission: Some("projects.projects.view"),
        }]
    }

    fn dashboard(&self) -> Vec<tradehall_core::dashboard::Source> {
        dashboard::sources()
    }

    fn tools(&self) -> Vec<Tool> {
        tools::all()
    }
}

impl ServiceProvider for Projects {
    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));
        app.events().discover(env!("CARGO_CRATE_NAME"));

        app.routing().web(|route| {
            route.middleware(Authenticate).group(|route| {
                route.get("/projects", projects::index);
                route.get("/projects/create", projects::create);
                route.post("/projects", projects::store);
                route.get("/projects/{project}", projects::show);
                route.patch("/projects/{project}", projects::update);
                route.post("/projects/{project}/tasks", tasks::store);
                route.patch("/tasks/{task}", tasks::update);
                route.post("/projects/{project}/milestones", milestones::store);
                route.post("/milestones/{milestone}/completion", milestone_completions::store);

                route.get("/clients/{client}/projects", client_projects::index);

                route.get("/portal/projects", portal::index);
                route.get("/portal/projects/{project}", portal::show);
            });
        });
    }
}
