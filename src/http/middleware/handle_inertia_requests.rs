use laravel::inertia::{self, Props, props};
use laravel::prelude::*;
use serde_json::json;
use tradehall_core::modules::ResolvedTab;
use tradehall_core::{NavItem, Registry, branding};

use crate::models::User;

pub struct HandleInertiaRequests;

impl inertia::Middleware for HandleInertiaRequests {
    async fn share(&self, request: &Request) -> laravel::Result<Props> {
        let user: Option<User> = request.user().await?;

        let navigation = match &user {
            Some(user) => navigation_for(user).await?,
            None => Vec::new(),
        };

        let client_tabs = match (&user, request.route("client").and_then(|id| id.parse().ok())) {
            (Some(user), Some(client_id)) if user.is_staff() => client_tabs_for(user, client_id).await?,
            _ => Vec::new(),
        };

        let settings_sections = match &user {
            Some(user) if request.path().starts_with("/settings") => {
                laravel::resolve::<Registry>().await?.settings_for(user).await?
            }
            _ => Vec::new(),
        };

        let brand = branding::current().await?;

        Ok(props! {
            name => brand.name.clone(),
            brand,
            settings_sections,
            auth => json!({
                "user": user.as_ref().map(|user| json!({
                    "id": user.id,
                    "name": user.name,
                    "email": user.email,
                    "is_staff": user.is_staff(),
                })),
            }),
            navigation,
            client_tabs,
            status => request.session().ok().and_then(|session| session.get::<String>("status")),
        })
    }

    fn error_page(&self) -> Option<&str> {
        Some("Error")
    }

    fn configure(&self, config: inertia::Config) -> inertia::Config {
        config.encrypt_history(true)
    }
}

async fn navigation_for(user: &User) -> laravel::Result<Vec<NavItem>> {
    let mut items = core_navigation(user).await?;
    let registry = laravel::resolve::<Registry>().await?;

    items.extend(registry.navigation_for(user).await?);
    items.push(NavItem {
        label: "Settings",
        href: "/settings",
        permission: None,
    });

    Ok(items)
}

async fn core_navigation(user: &User) -> laravel::Result<Vec<NavItem>> {
    if !user.is_staff() {
        return Ok(vec![NavItem {
            label: "Home",
            href: "/portal",
            permission: None,
        }]);
    }

    let mut items = vec![NavItem {
        label: "Dashboard",
        href: "/",
        permission: None,
    }];

    if user.can("clients.view").await? {
        items.push(NavItem {
            label: "Clients",
            href: "/clients",
            permission: None,
        });
    }

    Ok(items)
}

async fn client_tabs_for(user: &User, client_id: i64) -> laravel::Result<Vec<ResolvedTab>> {
    laravel::resolve::<Registry>()
        .await?
        .client_tabs_for(user, client_id)
        .await
}
