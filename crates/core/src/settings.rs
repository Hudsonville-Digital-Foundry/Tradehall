//! Settings an installation changes at runtime, such as its branding.
//!
//! Each setting is a JSON value under a key. Name keys `<module>.<thing>`, such as
//! `branding.profile` or `support.auto_close`, so modules don't collide. Settings that come from
//! the environment, such as API keys, belong in a config section instead.

use laravel::model::{create, update};
use serde::Serialize;
use serde::de::DeserializeOwned;

use crate::models::Setting;

/// The stored value, or `None` when the key was never set or no longer matches `T`.
pub async fn get<T: DeserializeOwned>(key: &str) -> laravel::Result<Option<T>> {
    let Some(setting) = Setting::query().filter(Setting::key.eq(key)).first().await? else {
        return Ok(None);
    };

    match serde_json::from_value(setting.value) {
        Ok(value) => Ok(Some(value)),
        Err(error) => {
            tracing::warn!(key, %error, "ignoring a stored setting that no longer parses");
            Ok(None)
        }
    }
}

pub async fn put<T: Serialize>(key: &str, value: &T) -> laravel::Result<()> {
    let value = serde_json::to_value(value)?;

    match Setting::query().filter(Setting::key.eq(key)).first().await? {
        Some(mut setting) => update!(setting { value }).await.map(|_| ()),
        None => create!(Setting { key, value }).await.map(|_| ()),
    }
}

pub async fn forget(key: &str) -> laravel::Result<()> {
    Setting::query().filter(Setting::key.eq(key)).delete().await?;

    Ok(())
}
