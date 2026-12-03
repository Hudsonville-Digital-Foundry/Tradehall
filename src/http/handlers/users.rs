use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};
use tradehall_core::access::{self, EVERYTHING, USERS};

use crate::http::handlers::invitations;
use crate::models::{Client, Role, RolePermission, User};

#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Kind {
    Staff,
    Contact,
}

#[laravel::query]
pub struct Filters {
    #[default]
    kind: Option<Kind>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewUser {
    #[validate(required, max_length(255))]
    name: String,
    #[transform(lowercase)]
    #[validate(required, email, max_length(255), unique(User::email))]
    email: String,
    kind: Kind,
    #[validate(required_if(kind, "staff"), exists(Role::id))]
    role_id: Option<i64>,
    #[validate(required_if(kind, "contact"), exists(Client::id))]
    client_id: Option<i64>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct UserForm {
    #[validate(required, max_length(255))]
    name: String,
    #[transform(lowercase)]
    #[validate(required, email, max_length(255))]
    email: String,
    #[validate(exists(Role::id))]
    role_id: Option<i64>,
    #[validate(exists(Client::id))]
    client_id: Option<i64>,
}

#[derive(Serialize)]
pub struct Row {
    id: i64,
    name: String,
    email: String,
    kind: Kind,
    role: Option<String>,
    client: Option<String>,
    active: bool,
    is_you: bool,
}

pub async fn index(Authenticated(user): Authenticated<User>, Query(filters): Query<Filters>) -> laravel::Result<Page> {
    access::authorize(&user, USERS).await?;

    let kind = filters.kind.unwrap_or(Kind::Staff);
    let accounts = match kind {
        Kind::Staff => User::query().filter(User::client_id.is_null()),
        Kind::Contact => User::query().filter(User::client_id.is_not_null()),
    }
    .order_by(User::name)
    .get()
    .await?;

    let roles = Role::all().await?;
    let clients = Client::all().await?;
    let users: Vec<Row> = accounts
        .into_iter()
        .filter(|account| !account.is_service_account())
        .map(|account| Row {
            id: account.id,
            is_you: account.id == user.id,
            active: account.is_active(),
            kind: if account.is_staff() { Kind::Staff } else { Kind::Contact },
            role: account
                .role_id
                .and_then(|id| roles.iter().find(|role| role.id == id))
                .map(|role| role.name.clone()),
            client: account
                .client_id
                .and_then(|id| clients.iter().find(|client| client.id == id))
                .map(|client| client.name.clone()),
            name: account.name,
            email: account.email,
        })
        .collect();

    Ok(inertia::render("Settings/Users/Index", props! { users, kind }))
}

pub async fn create(Authenticated(user): Authenticated<User>, Query(filters): Query<Filters>) -> laravel::Result<Page> {
    access::authorize(&user, USERS).await?;

    Ok(inertia::render(
        "Settings/Users/Create",
        props! {
            kind => filters.kind.unwrap_or(Kind::Staff),
            roles => assignable_roles(&user).await?,
            clients => Client::query().order_by(Client::name).get().await?,
        },
    ))
}

/// Creates the account with an unguessable password and emails an invitation to choose one.
pub async fn store(Authenticated(user): Authenticated<User>, Valid(form): Valid<NewUser>) -> laravel::Result<Redirect> {
    access::authorize(&user, USERS).await?;

    let (role_id, client_id) = match form.kind {
        Kind::Staff => (form.role_id, None),
        Kind::Contact => (None, form.client_id),
    };

    if let Some(role_id) = role_id {
        ensure_assignable(&user, role_id).await?;
    }

    let account = create!(User {
        name: form.name,
        email: form.email,
        password: laravel::str::random(48),
        role_id,
        client_id,
    })
    .await?;

    invitations::send(&account, &user).await?;

    inertia::flash("toast", format!("Invitation sent to {}.", account.email))?;

    Ok(Redirect::to(match form.kind {
        Kind::Staff => "/settings/users",
        Kind::Contact => "/settings/users?kind=contact",
    }))
}

pub async fn edit(Authenticated(user): Authenticated<User>, account: User) -> laravel::Result<Page> {
    access::authorize(&user, USERS).await?;
    ensure_manageable(&user, &account).await?;

    Ok(inertia::render(
        "Settings/Users/Edit",
        props! {
            account => serde_json::json!({
                "id": account.id,
                "name": account.name,
                "email": account.email,
                "role_id": account.role_id,
                "client_id": account.client_id,
                "kind": if account.is_staff() { Kind::Staff } else { Kind::Contact },
                "active": account.is_active(),
                "is_you": account.id == user.id,
            }),
            roles => assignable_roles(&user).await?,
            clients => Client::query().order_by(Client::name).get().await?,
        },
    ))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    mut account: User,
    Valid(form): Valid<UserForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, USERS).await?;
    ensure_manageable(&user, &account).await?;

    if User::query()
        .filter(User::email.eq(&form.email) & User::id.ne(account.id))
        .exists()
        .await?
    {
        invalid!(email => "Another account already uses that email.");
    }

    let (role_id, client_id) = if account.is_staff() {
        let Some(role_id) = form.role_id else {
            invalid!(role_id => "Pick a role.");
        };

        if account.id == user.id && Some(role_id) != account.role_id {
            invalid!(role_id => "You can't change your own role. Ask another owner.");
        }

        ensure_assignable(&user, role_id).await?;

        (Some(role_id), None)
    } else {
        let Some(client_id) = form.client_id else {
            invalid!(client_id => "Pick a client.");
        };

        (None, Some(client_id))
    };

    update!(account {
        name: form.name,
        email: form.email,
        role_id,
        client_id,
    })
    .await?;

    inertia::flash("toast", "User saved.")?;

    Ok(redirect!(index))
}

/// Roles shown in the role picker. Only someone holding every permission may hand it out.
async fn assignable_roles(user: &User) -> laravel::Result<Vec<Role>> {
    let roles = Role::query().order_by(Role::name).get().await?;

    if access::allows(user, EVERYTHING).await? {
        return Ok(roles);
    }

    let unrestricted = unrestricted_role_ids().await?;

    Ok(roles
        .into_iter()
        .filter(|role| !unrestricted.contains(&role.id))
        .collect())
}

async fn ensure_assignable(user: &User, role_id: i64) -> laravel::Result<()> {
    if !access::allows(user, EVERYTHING).await? && unrestricted_role_ids().await?.contains(&role_id) {
        invalid!(role_id => "Only an owner can give someone every permission.");
    }

    Ok(())
}

/// Only owners may change owners, so nobody can lock out the people above them.
pub(crate) async fn ensure_manageable(user: &User, account: &User) -> laravel::Result<()> {
    if account.is_service_account() {
        return Err(laravel::abort(404));
    }

    let account_unrestricted = match account.role_id {
        Some(role_id) => unrestricted_role_ids().await?.contains(&role_id),
        None => false,
    };

    if account_unrestricted && !access::allows(user, EVERYTHING).await? {
        return Err(laravel::abort(403));
    }

    Ok(())
}

pub(crate) async fn unrestricted_role_ids() -> laravel::Result<Vec<i64>> {
    Ok(RolePermission::query()
        .filter(RolePermission::permission.eq(EVERYTHING))
        .get()
        .await?
        .into_iter()
        .map(|grant| grant.role_id)
        .collect())
}
