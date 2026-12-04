use laravel::auth::{Authenticate, RedirectIfAuthenticated};
use laravel::http::middleware::PreventRequestForgery;
use laravel::prelude::*;
use laravel::routing::resource;

use crate::http::handlers::{
    branding, branding_logo, clients, dashboard, forgot_password, invitations, password, portal, profile,
    reset_password, roles, session, settings, setup, update_checks, updates, user_deactivations, user_invitations,
    users,
};

pub fn routes(route: &mut Router) {
    route.middleware(RedirectIfAuthenticated).group(|route| {
        route.get("/login", session::create);
        route.post("/login", session::store);
        route.get("/setup", setup::create);
        route.post("/setup", setup::store);
        route.get("/forgot-password", forgot_password::create);
        route.post("/forgot-password", forgot_password::store);
        route.get("/reset-password/{token}", reset_password::create);
        route.post("/reset-password", reset_password::store);
    });

    route.get("/invitations/{token}", invitations::show);
    route.post("/invitations", invitations::store);
    route.get("/branding/logo", branding_logo::show);

    route.middleware(Authenticate).group(|route| {
        route.get("/", dashboard::show);
        route.post("/logout", session::destroy);
        route.get("/portal", portal::show);

        resource!(clients::{index, create, store, show});

        route.get("/settings", settings::index);
        route.get("/settings/profile", profile::edit);
        route.put("/settings/profile", profile::update);
        route.get("/settings/password", password::edit);
        route.put("/settings/password", password::update);

        route.get("/settings/users", users::index);
        route.get("/settings/users/create", users::create);
        route.post("/settings/users", users::store);
        route.get("/settings/users/{user}/edit", users::edit);
        route.put("/settings/users/{user}", users::update);
        route.post("/settings/users/{user}/deactivation", user_deactivations::store);
        route.delete("/settings/users/{user}/deactivation", user_deactivations::destroy);
        route.post("/settings/users/{user}/invitation", user_invitations::store);

        route.get("/settings/roles", roles::index);
        route.get("/settings/roles/create", roles::create);
        route.post("/settings/roles", roles::store);
        route.get("/settings/roles/{role}/edit", roles::edit);
        route.put("/settings/roles/{role}", roles::update);
        route.delete("/settings/roles/{role}", roles::destroy);

        route.get("/settings/branding", branding::edit);
        route.put("/settings/branding", branding::update);
        route.post("/settings/branding/logo", branding_logo::store);
        route.delete("/settings/branding/logo", branding_logo::destroy);

        route.get("/settings/updates", updates::show);
        route.post("/settings/updates/check", update_checks::store);
    });

    route
        .fallback(async || laravel::abort(404))
        .without_middleware::<PreventRequestForgery>();
}
