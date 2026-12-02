use laravel::Application;
use laravel::foundation::ApplicationBuilder;

/// Create a fresh application for tests, reading `.env.testing` or `.env` with the overrides below.
pub fn create() -> Application {
    configure().create()
}

pub fn configure() -> ApplicationBuilder {
    crate::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            ("APP_ENV", "testing"),
            ("ANTHROPIC_API_KEY", "sk-ant-test"),
            ("APP_DEBUG", "true"),
            ("BCRYPT_ROUNDS", "4"),
            ("BROADCAST_CONNECTION", "discard"),
            ("CACHE_STORE", "memory"),
            ("FEATURE_STORE", "memory"),
            ("INERTIA_SSR", "false"),
            ("MAIL_MAILER", "log"),
            ("OTEL_SDK_DISABLED", "true"),
            ("QUEUE_CONNECTION", "sync"),
            ("SEARCH_ENGINE", "database"),
            ("SESSION_DRIVER", "memory"),
            ("SMS_SENDER", "log"),
            ("STRIPE_SECRET", "sk_test_tradehall"),
            ("STRIPE_WEBHOOK_SECRET", "whsec_tradehall"),
            ("WORKFLOW_STORE", "memory"),
        ])
        .refresh_database()
}

/// A staff member whose role holds exactly these permissions.
pub async fn staff_with(permissions: &[&str]) -> laravel::Result<crate::models::User> {
    use laravel::model::create;

    use crate::models::{Role, RolePermission, User};

    let role = create!(Role {
        name: format!("Role {}", laravel::str::random(8))
    })
    .await?;

    for permission in permissions {
        create!(RolePermission {
            role_id: role.id,
            permission: *permission
        })
        .await?;
    }

    create!(User::factory() { role_id: role.id }).await
}

/// A staff member who may do everything.
pub async fn owner() -> laravel::Result<crate::models::User> {
    staff_with(&[tradehall_core::access::EVERYTHING]).await
}

/// A portal login for one of the client's contacts.
pub async fn contact_of(client: &crate::models::Client) -> laravel::Result<crate::models::User> {
    use laravel::model::create;

    create!(crate::models::User::factory() { client_id: client.id }).await
}
