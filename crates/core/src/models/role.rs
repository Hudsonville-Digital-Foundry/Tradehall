use laravel::model::{HasMany, model};
use laravel::time::Timestamp;

#[model]
pub struct Role {
    pub id: i64,
    pub name: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[has_many]
    pub permissions: HasMany<RolePermission>,
}

#[model]
pub struct RolePermission {
    pub id: i64,
    pub role_id: i64,
    pub permission: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
