//! The module contract.
//!
//! A module is a crate that exposes one unit struct implementing both Laravel's
//! [`ServiceProvider`](laravel::foundation::ServiceProvider), for its routes, migrations, and
//! services, and [`Module`], which tells Tradehall how to present it. Applications install modules
//! with [`install!`](crate::install).

use std::sync::Arc;

use serde::Serialize;

use serde_json::Value;

use crate::dashboard::{self, Source, Widget};
use crate::models::User;
use crate::signals::SignalKind;
use crate::tools::{Tool, ToolError};

pub trait Module: Send + Sync + 'static {
    fn manifest(&self) -> Manifest;

    /// Permission keys the module checks, so accounts can grant them to roles.
    fn permissions(&self) -> Vec<Permission> {
        Vec::new()
    }

    /// Entries for the staff sidebar.
    fn navigation(&self) -> Vec<NavItem> {
        Vec::new()
    }

    /// Entries for the client portal's sidebar.
    fn portal_navigation(&self) -> Vec<NavItem> {
        Vec::new()
    }

    /// Tabs on a client's page. `{client}` in a tab's path becomes the client's ID.
    fn client_tabs(&self) -> Vec<ClientTab> {
        Vec::new()
    }

    /// Buttons on an unpaid invoice in the client portal, such as a payment provider's "Pay now".
    /// `{invoice}` in a path becomes the invoice's ID. The button posts to that path.
    fn invoice_actions(&self) -> Vec<InvoiceAction> {
        Vec::new()
    }

    /// Actions agents and MCP clients can take. See [`crate::tools`].
    fn tools(&self) -> Vec<Tool> {
        Vec::new()
    }

    /// Signals the module sends, which agents can be set to act on. See [`crate::signals`].
    fn signals(&self) -> Vec<SignalKind> {
        Vec::new()
    }

    /// Stats and lists for the staff dashboard. See [`crate::dashboard`].
    fn dashboard(&self) -> Vec<Source> {
        Vec::new()
    }

    /// Pages under Settings: the user's own preferences under [`SettingsGroup::Account`], and
    /// controls for the whole business under [`SettingsGroup::Business`]. Each page should render
    /// with `@/layouts/SettingsLayout` so it keeps the settings menu.
    fn settings(&self) -> Vec<SettingsSection> {
        Vec::new()
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum SettingsGroup {
    Account,
    Business,
}

#[derive(Clone, Debug, Serialize)]
pub struct SettingsSection {
    pub label: &'static str,
    pub href: &'static str,
    pub description: &'static str,
    pub group: SettingsGroup,
    /// Who may open the page. Business sections need one; account sections without one show to
    /// everyone, client contacts included.
    #[serde(skip)]
    pub permission: Option<&'static str>,
    /// Account sections only staff use, such as AI connections, set this so client contacts
    /// don't see them.
    #[serde(skip)]
    pub staff_only: bool,
}

#[derive(Clone, Debug, Serialize)]
pub struct InvoiceAction {
    pub label: &'static str,
    pub path: &'static str,
}

#[derive(Clone, Debug, Serialize)]
pub struct Manifest {
    pub id: &'static str,
    pub name: &'static str,
    pub version: &'static str,
    pub description: &'static str,
}

#[derive(Clone, Debug, Serialize)]
pub struct Permission {
    pub key: &'static str,
    pub label: &'static str,
}

#[derive(Clone, Debug, Serialize)]
pub struct PermissionGroup {
    pub name: &'static str,
    pub permissions: Vec<Permission>,
}

#[derive(Clone, Debug, Serialize)]
pub struct NavItem {
    pub label: &'static str,
    pub href: &'static str,
    #[serde(skip)]
    pub permission: Option<&'static str>,
}

#[derive(Clone, Debug, Serialize)]
pub struct ClientTab {
    pub label: &'static str,
    pub path: &'static str,
    #[serde(skip)]
    pub permission: Option<&'static str>,
}

#[derive(Clone, Debug, Serialize)]
pub struct ResolvedTab {
    pub label: &'static str,
    pub href: String,
}

/// Every module the application installed, in install order.
#[derive(Clone, Default)]
pub struct Registry {
    modules: Vec<Arc<dyn Module>>,
}

impl Registry {
    pub fn push(&mut self, module: impl Module) {
        self.modules.push(Arc::new(module));
    }

    pub fn manifests(&self) -> Vec<Manifest> {
        self.modules.iter().map(|module| module.manifest()).collect()
    }

    /// Every permission a role can hold: core's, then each module's.
    pub fn permissions(&self) -> Vec<Permission> {
        crate::access::core_permissions()
            .into_iter()
            .chain(self.modules.iter().flat_map(|module| module.permissions()))
            .collect()
    }

    /// The permissions grouped by who declared them, for the role form.
    pub fn permission_groups(&self) -> Vec<PermissionGroup> {
        std::iter::once(PermissionGroup {
            name: "Core",
            permissions: crate::access::core_permissions(),
        })
        .chain(self.modules.iter().filter_map(|module| {
            let permissions = module.permissions();

            (!permissions.is_empty()).then(|| PermissionGroup {
                name: module.manifest().name,
                permissions,
            })
        }))
        .collect()
    }

    /// The settings pages this user may open, core's first.
    pub async fn settings_for(&self, user: &User) -> laravel::Result<Vec<SettingsSection>> {
        let sections = crate::access::core_settings()
            .into_iter()
            .chain(self.modules.iter().flat_map(|module| module.settings()))
            .filter(|section| user.is_staff() || (section.group == SettingsGroup::Account && !section.staff_only))
            .collect();

        permitted(user, sections, |section| section.permission).await
    }

    pub async fn navigation_for(&self, user: &User) -> laravel::Result<Vec<NavItem>> {
        let items = if user.is_staff() {
            self.modules.iter().flat_map(|module| module.navigation()).collect()
        } else {
            self.modules
                .iter()
                .flat_map(|module| module.portal_navigation())
                .collect()
        };

        permitted(user, items, |item| item.permission).await
    }

    /// Every tool from core and the installed modules.
    pub fn tools(&self) -> Vec<Tool> {
        crate::core_tools::all()
            .into_iter()
            .chain(self.modules.iter().flat_map(|module| module.tools()))
            .collect()
    }

    pub fn tool(&self, name: &str) -> Option<Tool> {
        self.tools().into_iter().find(|tool| tool.name == name)
    }

    /// The tools this user may run. Only staff get tools.
    pub async fn tools_for(&self, user: &User) -> laravel::Result<Vec<Tool>> {
        if !user.is_staff() {
            return Ok(Vec::new());
        }

        permitted(user, self.tools(), |tool| tool.permission).await
    }

    /// Runs a tool as `user`, checking that they may.
    pub async fn call(&self, user: &User, name: &str, arguments: Value) -> Result<Value, ToolError> {
        let tool = self.tool(name).ok_or_else(|| ToolError::UnknownTool(name.to_owned()))?;

        let allowed = user.is_staff()
            && match tool.permission {
                Some(permission) => user.can(permission).await?,
                None => true,
            };

        if !allowed {
            return Err(ToolError::Denied(format!(
                "{} doesn't have permission to use {}.",
                user.name, tool.name
            )));
        }

        (tool.run)(crate::tools::Invocation {
            user: user.clone(),
            arguments,
        })
        .await
    }

    pub fn signals(&self) -> Vec<SignalKind> {
        self.modules.iter().flat_map(|module| module.signals()).collect()
    }

    /// The dashboard widgets this user may see, from core and every module, in order. A source
    /// that fails is left out and logged, so one broken module can't take the dashboard down.
    pub async fn dashboard_for(&self, user: &User) -> laravel::Result<Vec<Widget>> {
        let mut sources: Vec<Source> = dashboard::core_sources()
            .into_iter()
            .chain(self.modules.iter().flat_map(|module| module.dashboard()))
            .collect();
        sources.sort_by_key(|source| source.order);

        let mut widgets = Vec::new();

        for source in permitted(user, sources, |source| source.permission).await? {
            match (source.load)(user.clone()).await {
                Ok(loaded) => widgets.extend(loaded),
                Err(error) => tracing::error!(%error, "A dashboard source failed to load"),
            }
        }

        Ok(widgets)
    }

    pub fn invoice_actions_for(&self, invoice_id: i64) -> Vec<ResolvedTab> {
        self.modules
            .iter()
            .flat_map(|module| module.invoice_actions())
            .map(|action| ResolvedTab {
                label: action.label,
                href: action.path.replace("{invoice}", &invoice_id.to_string()),
            })
            .collect()
    }

    pub async fn client_tabs_for(&self, user: &User, client_id: i64) -> laravel::Result<Vec<ResolvedTab>> {
        let tabs = self.modules.iter().flat_map(|module| module.client_tabs()).collect();

        Ok(permitted(user, tabs, |tab| tab.permission)
            .await?
            .into_iter()
            .map(|tab| ResolvedTab {
                label: tab.label,
                href: tab.path.replace("{client}", &client_id.to_string()),
            })
            .collect())
    }
}

async fn permitted<T>(
    user: &User,
    items: Vec<T>,
    permission: impl Fn(&T) -> Option<&'static str>,
) -> laravel::Result<Vec<T>> {
    let mut allowed = Vec::with_capacity(items.len());

    for item in items {
        let visible = match permission(&item) {
            Some(key) => user.can(key).await?,
            None => true,
        };

        if visible {
            allowed.push(item);
        }
    }

    Ok(allowed)
}

/// Installs Tradehall's core and the given modules into an application.
///
/// ```ignore
/// .with_providers(|providers| {
///     tradehall_core::install!(providers, [tradehall_invoicing::Invoicing, tradehall_support::Support]);
/// })
/// ```
#[macro_export]
macro_rules! install {
    ($providers:expr, [$($module:path),* $(,)?]) => {{
        let mut registry = $crate::modules::Registry::default();
        $( registry.push($module); )*
        $providers.add($crate::CoreServiceProvider::new(registry));
        $( $providers.add($module); )*
    }};
}
