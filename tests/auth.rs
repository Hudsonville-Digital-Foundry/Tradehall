use app::models::{Client, User};
use app::testing::{contact_of, owner};
use laravel::testing::prelude::*;

#[laravel::test]
async fn guests_are_sent_to_the_login_page(app: Application) -> laravel::Result<()> {
    owner().await?;

    app.get("/").await.assert_redirect_to("/login");
    app.get("/clients").await.assert_redirect_to("/login");
    app.get("/invoices").await.assert_redirect_to("/login");

    Ok(())
}

#[laravel::test]
async fn the_login_page_renders(app: Application) -> laravel::Result<()> {
    owner().await?;

    app.get("/login")
        .await
        .assert_ok()
        .assert_inertia()
        .component("Auth/Login");

    Ok(())
}

#[laravel::test]
async fn staff_can_log_in(app: Application) -> laravel::Result<()> {
    let user = owner().await?;

    app.post("/login")
        .form([("email", user.email.as_str()), ("password", "password")])
        .await
        .assert_redirect_to("/");

    Ok(())
}

#[laravel::test]
async fn a_wrong_password_is_rejected(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.post("/login")
        .from("/login")
        .form([("email", user.email.as_str()), ("password", "wrong")])
        .await
        .assert_redirect_back_with_errors(&["email"]);

    Ok(())
}

#[laravel::test]
async fn client_contacts_land_on_the_portal(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    app.get("/").acting_as(&contact).await.assert_redirect_to("/portal");

    app.get("/portal")
        .acting_as(&contact)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Portal/Home")
        .equals("client.name", client.name.as_str());

    Ok(())
}
