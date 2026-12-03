use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::Serialize;
use tradehall_core::Registry;
use tradehall_core::access::{self, EVERYTHING, ROLES};

use crate::models::{Role, RolePermission, User};

#[laravel::input]
#[validate(authenticated)]
pub struct RoleForm {
    #[validate(required, max_length(100))]
    name: String,
    #[serde(default)]
    permissions: Vec<String>,
}

#[derive(Serialize)]
pub struct RoleSummary {
    id: i64,
    name: String,
    everything: bool,
    permissions: usize,
    users: usize,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, ROLES).await?;

    let grants = RolePermission::all().await?;
    let accounts = User::query().filter(User::role_id.is_not_null()).get().await?;
    let roles: Vec<RoleSummary> = Role::query()
        .order_by(Role::name)
        .get()
        .await?
        .into_iter()
        .map(|role| {
            let held: Vec<_> = grants.iter().filter(|grant| grant.role_id == role.id).collect();

            RoleSummary {
                everything: held.iter().any(|grant| grant.permission == EVERYTHING),
                permissions: held.len(),
                users: accounts
                    .iter()
                    .filter(|account| account.role_id == Some(role.id))
                    .count(),
                id: role.id,
                name: role.name,
            }
        })
        .collect();

    Ok(inertia::render("Settings/Roles/Index", props! { roles }))
}

pub async fn create(Authenticated(user): Authenticated<User>, registry: Inject<Registry>) -> laravel::Result<Page> {
    access::authorize(&user, ROLES).await?;

    Ok(inertia::render(
        "Settings/Roles/Form",
        props! {
            role => None::<Role>,
            granted => Vec::<String>::new(),
            groups => registry.permission_groups(),
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    registry: Inject<Registry>,
    Valid(form): Valid<RoleForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, ROLES).await?;
    let permissions = checked(&registry, &form)?;

    if Role::query().filter(Role::name.eq(&form.name)).exists().await? {
        invalid!(name => "There's already a role with that name.");
    }

    db::transaction(async |_| {
        let role = create!(Role { name: &form.name }).await?;
        grant(role.id, &permissions).await
    })
    .await?;

    inertia::flash("toast", format!("Created the {} role.", form.name))?;

    Ok(redirect!(index))
}

pub async fn edit(
    Authenticated(user): Authenticated<User>,
    registry: Inject<Registry>,
    role: Role,
) -> laravel::Result<Page> {
    access::authorize(&user, ROLES).await?;
    ensure_editable(&role).await?;

    let granted: Vec<String> = RolePermission::query()
        .filter(RolePermission::role_id.eq(role.id))
        .get()
        .await?
        .into_iter()
        .map(|grant| grant.permission)
        .collect();

    Ok(inertia::render(
        "Settings/Roles/Form",
        props! {
            role => Some(role),
            granted,
            groups => registry.permission_groups(),
        },
    ))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    registry: Inject<Registry>,
    mut role: Role,
    Valid(form): Valid<RoleForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, ROLES).await?;
    ensure_editable(&role).await?;
    let permissions = checked(&registry, &form)?;

    if Role::query()
        .filter(Role::name.eq(&form.name) & Role::id.ne(role.id))
        .exists()
        .await?
    {
        invalid!(name => "There's already a role with that name.");
    }

    db::transaction(async |_| {
        update!(role { name: &form.name }).await?;
        RolePermission::query()
            .filter(RolePermission::role_id.eq(role.id))
            .delete()
            .await?;
        grant(role.id, &permissions).await
    })
    .await?;

    inertia::flash("toast", format!("Saved the {} role.", form.name))?;

    Ok(redirect!(index))
}

/// Deletes a role nobody holds. AI agents count, since each works as its own account.
pub async fn destroy(Authenticated(user): Authenticated<User>, role: Role) -> laravel::Result<Redirect> {
    access::authorize(&user, ROLES).await?;
    ensure_editable(&role).await?;

    let holders = User::query().filter(User::role_id.eq(role.id)).count().await?;

    if holders > 0 {
        inertia::flash(
            "toast",
            format!(
                "Move the {holders} account(s) with the {} role to another role first.",
                role.name
            ),
        )?;
        return Ok(Redirect::back());
    }

    let name = role.name.clone();
    role.delete().await?;

    inertia::flash("toast", format!("Deleted the {name} role."))?;

    Ok(redirect!(index))
}

/// The role holding every permission is the owner's, and stays as it is so nobody can lock the
/// business out of its own settings.
async fn ensure_editable(role: &Role) -> laravel::Result<()> {
    let unrestricted = RolePermission::query()
        .filter(RolePermission::role_id.eq(role.id) & RolePermission::permission.eq(EVERYTHING))
        .exists()
        .await?;

    if unrestricted {
        return Err(laravel::abort(403));
    }

    Ok(())
}

fn checked(registry: &Registry, form: &RoleForm) -> laravel::Result<Vec<String>> {
    let known = registry.permissions();
    let mut permissions = form.permissions.clone();
    permissions.sort();
    permissions.dedup();

    if permissions
        .iter()
        .any(|key| !known.iter().any(|permission| permission.key == key))
    {
        invalid!(permissions => "One of those permissions isn't offered by core or an installed module.");
    }

    Ok(permissions)
}

async fn grant(role_id: i64, permissions: &[String]) -> laravel::Result<()> {
    for permission in permissions {
        create!(RolePermission { role_id, permission }).await?;
    }

    Ok(())
}
