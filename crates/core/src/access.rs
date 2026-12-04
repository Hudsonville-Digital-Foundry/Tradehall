//! Permission checks shared by core and every module.
//!
//! Modules declare permission keys such as `invoicing.invoices.manage`. Accounts group them into
//! roles, and a role holding `*` may do everything.

use crate::models::{RolePermission, User};
use crate::modules::{Permission, SettingsGroup, SettingsSection};

pub const EVERYTHING: &str = "*";

pub const USERS: &str = "users.manage";
pub const ROLES: &str = "roles.manage";
pub const BRANDING: &str = "branding.manage";
pub const UPDATES: &str = "system.updates";

/// The permissions core itself checks. Modules declare theirs through `Module::permissions`.
pub fn core_permissions() -> Vec<Permission> {
    vec![
        Permission {
            key: "clients.view",
            label: "View clients",
        },
        Permission {
            key: "clients.manage",
            label: "Add and edit clients",
        },
        Permission {
            key: USERS,
            label: "Add, edit, and deactivate staff and client logins",
        },
        Permission {
            key: ROLES,
            label: "Create and edit roles (whoever holds this can grant any permission)",
        },
        Permission {
            key: BRANDING,
            label: "Change the business name, logo, and colours",
        },
        Permission {
            key: UPDATES,
            label: "See which version is running and when a new one is out",
        },
    ]
}

pub(crate) fn core_settings() -> Vec<SettingsSection> {
    vec![
        SettingsSection {
            label: "Profile",
            href: "/settings/profile",
            description: "Your name and email address.",
            group: SettingsGroup::Account,
            permission: None,
            staff_only: false,
        },
        SettingsSection {
            label: "Password",
            href: "/settings/password",
            description: "Change your password and sign out other devices.",
            group: SettingsGroup::Account,
            permission: None,
            staff_only: false,
        },
        SettingsSection {
            label: "Users",
            href: "/settings/users",
            description: "Staff accounts and client portal logins.",
            group: SettingsGroup::Business,
            permission: Some(USERS),
            staff_only: true,
        },
        SettingsSection {
            label: "Roles and permissions",
            href: "/settings/roles",
            description: "What each role is allowed to do.",
            group: SettingsGroup::Business,
            permission: Some(ROLES),
            staff_only: true,
        },
        SettingsSection {
            label: "Branding",
            href: "/settings/branding",
            description: "Business name, logo, colour, and contact details clients see.",
            group: SettingsGroup::Business,
            permission: Some(BRANDING),
            staff_only: true,
        },
        SettingsSection {
            label: "About and updates",
            href: "/settings/updates",
            description: "The running version, new releases, and how to update.",
            group: SettingsGroup::Business,
            permission: Some(UPDATES),
            staff_only: true,
        },
    ]
}

pub async fn allows(user: &User, permission: &str) -> laravel::Result<bool> {
    let Some(role_id) = user.role_id else {
        return Ok(false);
    };

    if !user.is_active() {
        return Ok(false);
    }

    RolePermission::query()
        .filter(RolePermission::role_id.eq(role_id) & RolePermission::permission.is_in([permission, EVERYTHING]))
        .exists()
        .await
}

/// Responds with a `403` unless the user holds the permission.
pub async fn authorize(user: &User, permission: &str) -> laravel::Result<()> {
    if allows(user, permission).await? {
        return Ok(());
    }

    Err(laravel::abort(403))
}

/// Responds with a `404` unless the user may see the client's records.
///
/// Staff need the permission; a client's own contacts always see their client.
pub async fn authorize_client(user: &User, client_id: i64, permission: &str) -> laravel::Result<()> {
    if user.belongs_to_client(client_id) || (user.is_staff() && allows(user, permission).await?) {
        return Ok(());
    }

    Err(laravel::abort(404))
}
