use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;
use tradehall_core::{access, activity};

use crate::models::{Client, User};

#[laravel::input(fills = Client)]
#[validate(authenticated)]
pub struct NewClient {
    #[validate(required, max_length(255))]
    pub name: String,
    #[validate(email, max_length(255))]
    pub email: Option<String>,
    #[validate(max_length(50))]
    pub phone: Option<String>,
    pub notes: Option<String>,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, "clients.view").await?;

    let clients = Client::query().order_by(Client::name).get().await?;

    Ok(inertia::render(
        "Clients/Index",
        props! {
            clients,
            can_create => user.can("clients.manage").await?,
        },
    ))
}

pub async fn create(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, "clients.manage").await?;

    Ok(inertia::render("Clients/Create", ()))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<NewClient>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "clients.manage").await?;

    let client = create!(Client { ..input }).await?;

    Ok(redirect!(show, &client))
}

pub async fn show(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Page> {
    access::authorize(&user, "clients.view").await?;

    let contacts = User::query()
        .filter(User::client_id.eq(client.id))
        .order_by(User::name)
        .get()
        .await?;

    let activities = activity::recent(client.id, 25).await?;

    Ok(inertia::render("Clients/Show", props! { client, contacts, activities }))
}
