pub mod autopay;
pub mod billing;
pub mod card_management;
pub mod checkouts;
pub mod webhooks;

use tradehall_core::models::User;

/// The client a portal user belongs to. Staff have no portal billing.
fn client_of(user: &User) -> laravel::Result<i64> {
    user.client_id.ok_or_else(|| laravel::abort(404))
}
