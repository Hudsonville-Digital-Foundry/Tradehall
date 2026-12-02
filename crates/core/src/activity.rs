//! The client timeline: every module records what happened to a client here, so staff see one
//! history instead of a page per module.

use laravel::model::create;

use crate::models::Activity;

pub struct Entry<'a> {
    pub client_id: i64,
    pub user_id: Option<i64>,
    pub module: &'a str,
    pub description: String,
    pub url: Option<String>,
    /// Shown on the client's portal home as well as to staff.
    pub visible_to_client: bool,
}

pub async fn record(entry: Entry<'_>) -> laravel::Result<Activity> {
    create!(Activity {
        client_id: entry.client_id,
        user_id: entry.user_id,
        module: entry.module,
        description: entry.description,
        url: entry.url,
        visible_to_client: entry.visible_to_client,
    })
    .await
}

pub async fn recent(client_id: i64, limit: u64) -> laravel::Result<Vec<Activity>> {
    Activity::query()
        .with(Activity::user)
        .filter(Activity::client_id.eq(client_id))
        .order_by(Activity::id.desc())
        .limit(limit)
        .get()
        .await
}

pub async fn recent_for_client_view(client_id: i64, limit: u64) -> laravel::Result<Vec<Activity>> {
    Activity::query()
        .filter(Activity::client_id.eq(client_id) & Activity::visible_to_client.eq(true))
        .order_by(Activity::id.desc())
        .limit(limit)
        .get()
        .await
}
