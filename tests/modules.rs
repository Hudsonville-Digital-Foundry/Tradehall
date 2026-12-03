//! The module contract: installed modules add navigation and client tabs, filtered by permission.

use app::models::Client;
use app::testing::{contact_of, owner, staff_with};
use laravel::testing::prelude::*;

#[laravel::test]
async fn owners_see_every_modules_navigation(app: Application) -> laravel::Result<()> {
    let user = owner().await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("Dashboard")
        .has_count("modules", 7)
        .contains("navigation", json!({ "label": "Invoices", "href": "/invoices" }))
        .contains("navigation", json!({ "label": "Tickets", "href": "/tickets" }))
        .contains("navigation", json!({ "label": "Projects", "href": "/projects" }))
        .contains("navigation", json!({ "label": "Agents", "href": "/agents" }))
        .contains("navigation", json!({ "label": "Settings", "href": "/settings" }));

    Ok(())
}

#[laravel::test]
async fn navigation_follows_permissions(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["support.tickets.view"]).await?;

    app.get("/").acting_as(&user).await.assert_inertia().equals(
        "navigation",
        json!([
            { "label": "Dashboard", "href": "/" },
            { "label": "Tickets", "href": "/tickets" },
            { "label": "Settings", "href": "/settings" },
        ]),
    );

    Ok(())
}

#[laravel::test]
async fn client_contacts_get_portal_navigation(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    app.get("/portal").acting_as(&contact).await.assert_inertia().equals(
        "navigation",
        json!([
            { "label": "Home", "href": "/portal" },
            { "label": "Invoices", "href": "/portal/invoices" },
            { "label": "Projects", "href": "/portal/projects" },
            { "label": "Billing", "href": "/portal/billing" },
            { "label": "Support", "href": "/portal/tickets" },
            { "label": "Settings", "href": "/settings" },
        ]),
    );

    Ok(())
}

#[laravel::test]
async fn client_pages_show_the_tabs_the_user_may_open(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let user = staff_with(&["clients.view", "timesheets.time.log"]).await?;
    let path = format!("/clients/{}", client.id);

    app.get(&path)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("Clients/Show")
        .equals(
            "client_tabs",
            json!([{ "label": "Time", "href": format!("{path}/time") }]),
        );

    Ok(())
}
