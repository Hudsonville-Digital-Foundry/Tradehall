use laravel::model::{BelongsTo, model};
use laravel::time::Timestamp;

use crate::models::User;

/// One line on a client's timeline, written by whichever module did the work.
#[model]
pub struct Activity {
    pub id: i64,
    pub client_id: i64,
    pub user_id: Option<i64>,
    pub module: String,
    pub description: String,
    pub url: Option<String>,
    #[default]
    pub visible_to_client: bool,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<Option<User>>,
}
