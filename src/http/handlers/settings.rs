use laravel::inertia::{self, Page};
use laravel::prelude::*;

use crate::models::User;

/// The settings menu. On a phone it is the page itself; on wider screens every settings page
/// shows the same menu beside it.
pub async fn index(Authenticated(_user): Authenticated<User>) -> Page {
    inertia::render("Settings/Index", ())
}
