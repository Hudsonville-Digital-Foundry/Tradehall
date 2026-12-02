//! Permission checks shared by core and every module.
//!
//! Modules declare permission keys such as `invoicing.invoices.manage`. Accounts group them into
//! roles, and a role holding `*` may do everything.

use crate::models::{RolePermission, User};

pub const EVERYTHING: &str = "*";

pub async fn allows(user: &User, permission: &str) -> laravel::Result<bool> {
    let Some(role_id) = user.role_id else {
        return Ok(false);
    };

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
