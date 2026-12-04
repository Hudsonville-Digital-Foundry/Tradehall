//! Settings: a user's own profile and password, and the business's users, roles, and branding.

use app::http::handlers::invitations::InvitationMail;
use app::models::{Client, Role, RolePermission, User};
use app::testing::{contact_of, owner, staff_with};
use laravel::auth::ResetPasswordEmail;
use laravel::http::client::Attachment;
use laravel::mail;
use laravel::model::create;
use laravel::testing::prelude::*;

const PASSWORD: &str = "a-long-New-passw0rd!";

async fn role_with(name: &str, permissions: &[&str]) -> laravel::Result<Role> {
    let role = create!(Role { name }).await?;

    for permission in permissions {
        create!(RolePermission {
            role_id: role.id,
            permission: *permission
        })
        .await?;
    }

    Ok(role)
}

fn invitation_token(mail: &laravel::mail::MailFake) -> String {
    let queued = mail.queued::<InvitationMail>();
    let url = &queued.last().expect("an invitation").mailable().url;

    url.rsplit('/').next().unwrap().to_owned()
}

// The menu.

#[laravel::test]
async fn staff_see_the_sections_their_permissions_allow(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["mcp.connect"]).await?;

    app.get("/settings")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Settings/Index")
        .has_count("settings_sections", 3)
        .contains(
            "settings_sections",
            json!({
                "label": "AI connections",
                "href": "/settings/connections",
                "description": "Connect Claude or another MCP client to work with your permissions.",
                "group": "account",
            }),
        );

    Ok(())
}

#[laravel::test]
async fn owners_see_every_business_section(app: Application) -> laravel::Result<()> {
    let user = owner().await?;

    app.get("/settings")
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("settings_sections", 7);

    Ok(())
}

#[laravel::test]
async fn client_contacts_only_manage_their_own_account(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    app.get("/settings")
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("settings_sections", 2);
    app.get("/settings/profile").acting_as(&contact).await.assert_ok();
    app.get("/settings/users").acting_as(&contact).await.assert_forbidden();
    app.get("/settings/branding")
        .acting_as(&contact)
        .await
        .assert_forbidden();

    Ok(())
}

// Profile and password.

#[laravel::test]
async fn users_can_rename_themselves(app: Application) -> laravel::Result<()> {
    let user = staff_with(&[]).await?;

    app.put("/settings/profile")
        .acting_as(&user)
        .form([("name", "Renamed Person"), ("email", user.email.as_str())])
        .await
        .assert_redirect_to("/settings/profile");

    app.assert_database_has("users", json!({ "id": user.id, "name": "Renamed Person" }))
        .await;

    Ok(())
}

#[laravel::test]
async fn changing_email_needs_the_current_password(app: Application) -> laravel::Result<()> {
    let user = staff_with(&[]).await?;

    app.put("/settings/profile")
        .acting_as(&user)
        .from("/settings/profile")
        .form([("name", user.name.as_str()), ("email", "new@example.com")])
        .await
        .assert_redirect_back_with_errors(&["current_password"]);

    app.put("/settings/profile")
        .acting_as(&user)
        .form([
            ("name", user.name.as_str()),
            ("email", "New@Example.com"),
            ("current_password", "password"),
        ])
        .await
        .assert_redirect_to("/settings/profile");

    app.assert_database_has("users", json!({ "id": user.id, "email": "new@example.com" }))
        .await;

    Ok(())
}

#[laravel::test]
async fn an_email_already_in_use_is_rejected(app: Application) -> laravel::Result<()> {
    let user = staff_with(&[]).await?;
    let other = User::factory().create().await?;

    app.put("/settings/profile")
        .acting_as(&user)
        .from("/settings/profile")
        .form([
            ("name", user.name.as_str()),
            ("email", other.email.as_str()),
            ("current_password", "password"),
        ])
        .await
        .assert_redirect_back_with_errors(&["email"]);

    Ok(())
}

#[laravel::test]
async fn users_can_change_their_password(app: Application) -> laravel::Result<()> {
    let user = staff_with(&[]).await?;

    app.put("/settings/password")
        .acting_as(&user)
        .from("/settings/password")
        .form([
            ("current_password", "wrong"),
            ("password", PASSWORD),
            ("password_confirmation", PASSWORD),
        ])
        .await
        .assert_redirect_back_with_errors(&["current_password"]);

    app.put("/settings/password")
        .acting_as(&user)
        .form([
            ("current_password", "password"),
            ("password", PASSWORD),
            ("password_confirmation", PASSWORD),
        ])
        .await
        .assert_redirect_to("/settings/password");

    app.post("/logout").acting_as(&user).await;
    app.post("/login")
        .form([("email", user.email.as_str()), ("password", PASSWORD)])
        .await
        .assert_redirect_to("/");

    Ok(())
}

#[laravel::test]
async fn forgotten_passwords_can_be_reset(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let user = staff_with(&[]).await?;

    app.post("/forgot-password")
        .form([("email", user.email.as_str())])
        .await
        .assert_redirect_to("/forgot-password");

    let emails = mail.queued::<ResetPasswordEmail>();
    let token = emails[0].mailable().token.clone();

    app.get(format!("/reset-password/{token}?email={}", user.email))
        .await
        .assert_inertia()
        .component("Auth/ResetPassword")
        .equals("valid", true);

    app.post("/reset-password")
        .form([
            ("token", token.as_str()),
            ("email", user.email.as_str()),
            ("password", PASSWORD),
            ("password_confirmation", PASSWORD),
        ])
        .await
        .assert_redirect_to("/");

    Ok(())
}

#[laravel::test]
async fn deactivated_users_get_no_reset_link(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let user = create!(User::factory() {
        deactivated_at: laravel::now()
    })
    .await?;

    app.post("/forgot-password")
        .form([("email", user.email.as_str())])
        .await
        .assert_redirect_to("/forgot-password");

    mail.assert_queued_times::<ResetPasswordEmail>(0);

    Ok(())
}

// Users.

#[laravel::test]
async fn managing_users_needs_permission(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["clients.view"]).await?;
    let role_id = user.role_id.unwrap().to_string();

    app.get("/settings/users").acting_as(&user).await.assert_forbidden();
    app.post("/settings/users")
        .acting_as(&user)
        .form([
            ("name", "X"),
            ("email", "x@example.com"),
            ("kind", "staff"),
            ("role_id", role_id.as_str()),
        ])
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn the_user_list_leaves_out_agent_accounts(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    create!(User::factory() {
        email: "agent-abc@agents.tradehall.invalid",
        role_id: user.role_id,
    })
    .await?;
    let client = Client::factory().create().await?;
    contact_of(&client).await?;

    app.get("/settings/users")
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("Settings/Users/Index")
        .has_count("users", 1);
    app.get("/settings/users?kind=contact")
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("users", 1)
        .equals("users.0.client", client.name.as_str());

    Ok(())
}

#[laravel::test]
async fn invited_staff_choose_a_password_and_sign_in(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let admin = owner().await?;
    let role = role_with("Technician", &["clients.view"]).await?;
    let role_id = role.id.to_string();

    app.post("/settings/users")
        .acting_as(&admin)
        .form([
            ("name", "Nina New"),
            ("email", "Nina@Example.com"),
            ("kind", "staff"),
            ("role_id", role_id.as_str()),
        ])
        .await
        .assert_redirect_to("/settings/users");

    app.assert_database_has(
        "users",
        json!({ "email": "nina@example.com", "role_id": role.id, "client_id": null }),
    )
    .await;
    mail.assert_queued_where::<InvitationMail>(|queued| {
        queued.has_to("nina@example.com") && queued.mailable().invited_by == admin.name
    });

    let token = invitation_token(&mail);

    app.get(format!("/invitations/{token}"))
        .await
        .assert_inertia()
        .component("Auth/AcceptInvitation")
        .equals("invitee.email", "nina@example.com");

    app.post("/invitations")
        .form([
            ("token", token.as_str()),
            ("password", PASSWORD),
            ("password_confirmation", PASSWORD),
        ])
        .await
        .assert_redirect_to("/");

    app.post("/invitations")
        .from(&format!("/invitations/{token}"))
        .form([
            ("token", token.as_str()),
            ("password", PASSWORD),
            ("password_confirmation", PASSWORD),
        ])
        .await
        .assert_redirect_back_with_errors(&["token"]);

    Ok(())
}

#[laravel::test]
async fn client_contacts_can_be_invited(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let admin = owner().await?;
    let client = Client::factory().create().await?;
    let client_id = client.id.to_string();

    app.post("/settings/users")
        .acting_as(&admin)
        .form([
            ("name", "Carl Contact"),
            ("email", "carl@example.com"),
            ("kind", "contact"),
            ("client_id", client_id.as_str()),
        ])
        .await
        .assert_redirect_to("/settings/users?kind=contact");

    app.assert_database_has(
        "users",
        json!({ "email": "carl@example.com", "client_id": client.id, "role_id": null }),
    )
    .await;
    mail.assert_queued::<InvitationMail>();

    Ok(())
}

#[laravel::test]
async fn staff_need_a_role_and_contacts_a_client(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;

    app.post("/settings/users")
        .acting_as(&admin)
        .from("/settings/users/create")
        .form([("name", "No Role"), ("email", "norole@example.com"), ("kind", "staff")])
        .await
        .assert_redirect_back_with_errors(&["role_id"]);
    app.post("/settings/users")
        .acting_as(&admin)
        .from("/settings/users/create")
        .form([
            ("name", "No Client"),
            ("email", "noclient@example.com"),
            ("kind", "contact"),
        ])
        .await
        .assert_redirect_back_with_errors(&["client_id"]);

    Ok(())
}

#[laravel::test]
async fn only_owners_can_hand_out_every_permission(app: Application) -> laravel::Result<()> {
    let manager = staff_with(&["users.manage"]).await?;
    let owners = role_with("Owner", &["*"]).await?;
    let owner_id = owners.id.to_string();

    app.get("/settings/users/create")
        .acting_as(&manager)
        .await
        .assert_inertia()
        .has_count("roles", 1);

    app.post("/settings/users")
        .acting_as(&manager)
        .from("/settings/users/create")
        .form([
            ("name", "Sneaky"),
            ("email", "sneaky@example.com"),
            ("kind", "staff"),
            ("role_id", owner_id.as_str()),
        ])
        .await
        .assert_redirect_back_with_errors(&["role_id"]);

    let an_owner = create!(User::factory() { role_id: owners.id }).await?;

    app.get(format!("/settings/users/{}/edit", an_owner.id))
        .acting_as(&manager)
        .await
        .assert_forbidden();
    app.post(format!("/settings/users/{}/deactivation", an_owner.id))
        .acting_as(&manager)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn nobody_changes_their_own_role(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;
    let other = role_with("Technician", &[]).await?;
    let other_id = other.id.to_string();

    app.put(format!("/settings/users/{}", admin.id))
        .acting_as(&admin)
        .from(&format!("/settings/users/{}/edit", admin.id))
        .form([
            ("name", admin.name.as_str()),
            ("email", admin.email.as_str()),
            ("role_id", other_id.as_str()),
        ])
        .await
        .assert_redirect_back_with_errors(&["role_id"]);

    Ok(())
}

#[laravel::test]
async fn admins_can_edit_a_user(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;
    let role = role_with("Technician", &[]).await?;
    let other = role_with("Bookkeeper", &[]).await?;
    let user = create!(User::factory() { role_id: role.id }).await?;
    let other_id = other.id.to_string();

    app.put(format!("/settings/users/{}", user.id))
        .acting_as(&admin)
        .form([
            ("name", "Changed Name"),
            ("email", user.email.as_str()),
            ("role_id", other_id.as_str()),
        ])
        .await
        .assert_redirect_to("/settings/users");

    app.assert_database_has(
        "users",
        json!({ "id": user.id, "name": "Changed Name", "role_id": other.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn deactivated_users_cannot_sign_in_or_act(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;
    let user = staff_with(&["clients.view"]).await?;

    app.post(format!("/settings/users/{}/deactivation", user.id))
        .acting_as(&admin)
        .from("/settings/users")
        .await
        .assert_redirect();

    let user = User::find_or_fail(user.id).await?;
    assert!(!user.is_active());
    assert!(!user.can("clients.view").await?);

    app.post("/login")
        .from("/login")
        .form([("email", user.email.as_str()), ("password", "password")])
        .await
        .assert_redirect_back_with_errors(&["email"]);

    Ok(())
}

#[laravel::test]
async fn admins_cannot_deactivate_themselves(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;

    app.post(format!("/settings/users/{}/deactivation", admin.id))
        .acting_as(&admin)
        .from("/settings/users")
        .await
        .assert_redirect();

    assert!(User::find_or_fail(admin.id).await?.is_active());

    Ok(())
}

#[laravel::test]
async fn reactivating_sends_a_new_invitation(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let admin = owner().await?;
    let user = create!(User::factory() {
        deactivated_at: laravel::now()
    })
    .await?;

    app.delete(format!("/settings/users/{}/deactivation", user.id))
        .acting_as(&admin)
        .from("/settings/users")
        .await
        .assert_redirect();

    assert!(User::find_or_fail(user.id).await?.is_active());
    mail.assert_queued_where::<InvitationMail>(|queued| queued.has_to(&user.email));

    Ok(())
}

// Roles.

#[laravel::test]
async fn roles_can_be_created_with_known_permissions(app: Application) -> laravel::Result<()> {
    let admin = staff_with(&["roles.manage"]).await?;

    app.get("/settings/roles/create")
        .acting_as(&admin)
        .await
        .assert_inertia()
        .component("Settings/Roles/Form")
        .equals("groups.0.name", "Core");

    app.post("/settings/roles")
        .acting_as(&admin)
        .form([
            ("name", "Bookkeeper"),
            ("permissions[]", "invoicing.invoices.view"),
            ("permissions[]", "clients.view"),
        ])
        .await
        .assert_redirect_to("/settings/roles");

    let role = Role::first_where(Role::name.eq("Bookkeeper")).await?.expect("the role");
    app.assert_database_has(
        "role_permissions",
        json!({ "role_id": role.id, "permission": "invoicing.invoices.view" }),
    )
    .await;

    app.post("/settings/roles")
        .acting_as(&admin)
        .from("/settings/roles/create")
        .form([("name", "Sneaky"), ("permissions[]", "*")])
        .await
        .assert_redirect_back_with_errors(&["permissions"]);

    Ok(())
}

#[laravel::test]
async fn editing_a_role_replaces_its_permissions(app: Application) -> laravel::Result<()> {
    let admin = staff_with(&["roles.manage"]).await?;
    let role = role_with("Technician", &["clients.view", "support.tickets.view"]).await?;

    app.put(format!("/settings/roles/{}", role.id))
        .acting_as(&admin)
        .form([("name", "Senior tech"), ("permissions[]", "clients.manage")])
        .await
        .assert_redirect_to("/settings/roles");

    app.assert_database_has("roles", json!({ "id": role.id, "name": "Senior tech" }))
        .await;
    app.assert_database_has(
        "role_permissions",
        json!({ "role_id": role.id, "permission": "clients.manage" }),
    )
    .await;
    app.assert_database_missing(
        "role_permissions",
        json!({ "role_id": role.id, "permission": "clients.view" }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn the_owner_role_cannot_be_changed(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;

    app.get(format!("/settings/roles/{}/edit", admin.role_id.unwrap()))
        .acting_as(&admin)
        .await
        .assert_forbidden();
    app.delete(format!("/settings/roles/{}", admin.role_id.unwrap()))
        .acting_as(&admin)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn roles_in_use_are_not_deleted(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;
    let used = role_with("Technician", &[]).await?;
    create!(User::factory() { role_id: used.id }).await?;
    let unused = role_with("Spare", &[]).await?;

    app.delete(format!("/settings/roles/{}", used.id))
        .acting_as(&admin)
        .from("/settings/roles")
        .await
        .assert_redirect();
    app.delete(format!("/settings/roles/{}", unused.id))
        .acting_as(&admin)
        .await
        .assert_redirect_to("/settings/roles");

    app.assert_database_has("roles", json!({ "id": used.id })).await;
    app.assert_database_missing("roles", json!({ "id": unused.id })).await;

    Ok(())
}

// Branding.

#[laravel::test]
async fn branding_renames_the_business_everywhere(app: Application) -> laravel::Result<()> {
    let admin = staff_with(&["branding.manage"]).await?;

    app.put("/settings/branding")
        .acting_as(&admin)
        .form([
            ("name", "Hudsonville Digital"),
            ("color", "#1D4ED8"),
            ("support_email", "help@example.com"),
            ("hide_powered_by", "true"),
        ])
        .await
        .assert_redirect_to("/settings/branding");

    app.get("/login")
        .await
        .assert_inertia()
        .equals("name", "Hudsonville Digital")
        .equals("brand.color", "#1d4ed8")
        .equals("brand.support_email", "help@example.com")
        .equals("brand.powered_by", false);

    Ok(())
}

#[laravel::test]
async fn a_bad_colour_is_rejected(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;

    app.put("/settings/branding")
        .acting_as(&admin)
        .from("/settings/branding")
        .form([("color", "blue")])
        .await
        .assert_redirect_back_with_errors(&["color"]);

    Ok(())
}

#[laravel::test]
async fn branding_needs_permission(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["clients.view"]).await?;

    app.get("/settings/branding").acting_as(&user).await.assert_forbidden();
    app.put("/settings/branding")
        .acting_as(&user)
        .form([("name", "Nope")])
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn a_logo_is_stored_and_served(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;

    app.get("/branding/logo").await.assert_not_found();

    app.post("/settings/branding/logo")
        .acting_as(&admin)
        .attach("logo", Attachment::fake_image("logo.png", 120, 40))
        .await
        .assert_redirect_to("/settings/branding");

    app.get("/branding/logo")
        .await
        .assert_ok()
        .assert_header("content-type", "image/png");

    app.delete("/settings/branding/logo")
        .acting_as(&admin)
        .await
        .assert_redirect_to("/settings/branding");
    app.get("/branding/logo").await.assert_not_found();

    Ok(())
}

#[laravel::test]
async fn a_logo_must_be_an_image(app: Application) -> laravel::Result<()> {
    let admin = owner().await?;

    app.post("/settings/branding/logo")
        .acting_as(&admin)
        .from("/settings/branding")
        .attach("logo", Attachment::fake("logo.svg", 4))
        .await
        .assert_redirect_back_with_errors(&["logo"]);

    Ok(())
}
