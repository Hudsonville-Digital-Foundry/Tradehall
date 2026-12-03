use laravel::model::model;
use laravel::time::Timestamp;

/// One stored setting. Read and write them through [`crate::settings`].
#[model]
pub struct Setting {
    pub id: i64,
    pub key: String,
    pub value: serde_json::Value,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
