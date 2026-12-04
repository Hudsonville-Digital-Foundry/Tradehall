use std::collections::HashMap;

use laravel::inertia::{self, props};
use laravel::prelude::*;
use serde::Serialize;
use tradehall_core::Registry;
use tradehall_core::access::UPDATES;
use tradehall_core::models::Activity;

use crate::http::handlers::portal;
use crate::models::{Client, User};
use crate::updates;

#[derive(Serialize)]
struct RecentActivity {
    #[serde(flatten)]
    activity: Activity,
    client: Option<ClientName>,
}

#[derive(Serialize)]
struct ClientName {
    id: i64,
    name: String,
}

#[laravel::auth::page(home)]
pub async fn show(Authenticated(user): Authenticated<User>, registry: Inject<Registry>) -> laravel::Result<Response> {
    if !user.is_staff() {
        return Ok(redirect!(portal::show).into_response());
    }

    let widgets = registry.dashboard_for(&user).await?;
    let update = if user.can(UPDATES).await? {
        updates::available().await?
    } else {
        None
    };
    let (clients, activity) = if user.can("clients.view").await? {
        (Client::query().count().await?, recent_activity().await?)
    } else {
        (0, Vec::new())
    };

    Ok(inertia::render(
        "Dashboard",
        props! {
            widgets,
            clients,
            activity,
            modules => registry.manifests(),
            update,
        },
    )
    .into_response())
}

/// The latest work across every client, newest first.
async fn recent_activity() -> laravel::Result<Vec<RecentActivity>> {
    let activities = Activity::query()
        .with(Activity::user)
        .order_by(Activity::id.desc())
        .limit(12)
        .get()
        .await?;

    let ids: Vec<i64> = activities.iter().map(|activity| activity.client_id).collect();
    let names: HashMap<i64, String> = Client::query()
        .filter(Client::id.is_in(ids))
        .get()
        .await?
        .into_iter()
        .map(|client| (client.id, client.name))
        .collect();

    Ok(activities
        .into_iter()
        .map(|activity| RecentActivity {
            client: names.get(&activity.client_id).map(|name| ClientName {
                id: activity.client_id,
                name: name.clone(),
            }),
            activity,
        })
        .collect())
}
