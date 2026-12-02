use app::models::Client;
use app::testing::{contact_of, owner, staff_with};
use laravel::testing::prelude::*;

#[laravel::test]
async fn staff_with_permission_see_the_client_list(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["clients.view"]).await?;
    Client::factory().count(2).create().await?;

    app.get("/clients")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Clients/Index")
        .has_count("clients", 2)
        .equals("can_create", false);

    Ok(())
}

#[laravel::test]
async fn staff_without_permission_are_forbidden(app: Application) -> laravel::Result<()> {
    let user = staff_with(&[]).await?;

    app.get("/clients").acting_as(&user).await.assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn client_contacts_cannot_see_other_clients(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    app.get("/clients").acting_as(&contact).await.assert_forbidden();
    app.get(route!(app::http::handlers::clients::show, &client)?)
        .acting_as(&contact)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn managers_can_create_clients(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["clients.view", "clients.manage"]).await?;

    app.post("/clients")
        .acting_as(&user)
        .form([("name", "Harbor Dental"), ("email", "office@harbor.test")])
        .await
        .assert_redirect();

    app.assert_database_has(
        "clients",
        json!({ "name": "Harbor Dental", "email": "office@harbor.test" }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn a_client_needs_a_name(app: Application) -> laravel::Result<()> {
    let user = owner().await?;

    app.post("/clients")
        .acting_as(&user)
        .from("/clients/create")
        .form([("name", "")])
        .await
        .assert_redirect_back_with_errors(&["name"]);

    Ok(())
}
