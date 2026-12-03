//! Tradehall's kernel: the entities every module shares, permission checks, billing intake, and
//! the module contract.

pub mod access;
pub mod activity;
pub mod billing;
pub mod branding;
pub mod core_tools;
pub mod dashboard;
pub mod models;
pub mod modules;
pub mod settings;
pub mod signals;
pub mod tools;

use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;

pub use modules::{
    ClientTab, InvoiceAction, Manifest, Module, NavItem, Permission, PermissionGroup, Registry, SettingsGroup,
    SettingsSection,
};
pub use signals::SignalKind;
pub use tools::{Effect, Invocation, Tool, ToolError};

pub struct CoreServiceProvider {
    registry: Registry,
}

impl CoreServiceProvider {
    pub fn new(registry: Registry) -> Self {
        Self { registry }
    }
}

impl ServiceProvider for CoreServiceProvider {
    fn register(&self, app: &mut Registrar) {
        app.instance(self.registry.clone());
        app.migrations().add(laravel::db::migrations!("database/migrations"));
    }
}
