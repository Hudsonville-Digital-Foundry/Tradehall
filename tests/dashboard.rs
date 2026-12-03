//! The staff dashboard: core and modules add stats and lists, filtered by permission.

use app::models::Client;
use app::testing::{contact_of, owner, staff_with};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::testing::prelude::*;
use tradehall_invoicing::billing::{Draft, Line, issue};
use tradehall_support::conversation;
use tradehall_support::models::Priority;

#[laravel::test]
async fn owners_see_every_modules_widgets(app: Application) -> laravel::Result<()> {
    let user = owner().await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("Dashboard")
        .has_count("widgets", 10)
        .equals("widgets.0.label", "Tickets waiting on staff")
        .equals("widgets.2.label", "Outstanding")
        .equals("widgets.5.label", "Unbilled work")
        .equals("widgets.6.label", "Tasks due this week")
        .equals("widgets.8.label", "Your hours this week")
        .equals("widgets.9.label", "Agent actions to approve");

    Ok(())
}

#[laravel::test]
async fn widgets_follow_permissions(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["support.tickets.view"]).await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("widgets", 2)
        .equals("widgets.0.kind", "stat")
        .equals("widgets.1.kind", "list")
        .equals("clients", 0)
        .has_count("activity", 0);

    Ok(())
}

#[laravel::test]
async fn urgent_client_tickets_need_attention(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["support.tickets.view"]).await?;
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let ticket = conversation::open(
        client.id,
        &contact,
        "Email is down".to_owned(),
        "Nobody can sign in.".to_owned(),
        Priority::Urgent,
    )
    .await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("widgets.0.value", 1)
        .equals("widgets.0.tone", "attention")
        .equals("widgets.0.detail", "1 urgent or high priority")
        .equals("widgets.1.items.0.href", format!("/tickets/{}", ticket.id))
        .equals("widgets.1.items.0.badge.label", "Urgent");

    Ok(())
}

#[laravel::test]
async fn overdue_invoices_are_listed(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["invoicing.invoices.view"]).await?;
    let client = Client::factory().create().await?;
    let today = laravel::now().date();
    let invoice = issue(Draft {
        client_id: client.id,
        issued_on: today.checked_sub(40.days())?,
        due_on: today.checked_sub(10.days())?,
        notes: None,
        lines: vec![Line {
            description: "Support block".to_owned(),
            quantity: "1".parse::<Decimal>().expect("a decimal"),
            unit_price: "150.00".parse::<Decimal>().expect("a decimal"),
            billable_item_id: None,
        }],
    })
    .await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("widgets", 3)
        .equals("widgets.0.label", "Outstanding")
        .equals("widgets.0.format", "money")
        .equals("widgets.0.tone", "attention")
        .equals("widgets.0.detail", "$150.00 overdue")
        .equals("widgets.2.items.0.href", format!("/invoices/{}", invoice.id))
        .equals("widgets.2.items.0.badge.label", "10d late");

    Ok(())
}

#[laravel::test]
async fn client_contacts_go_to_the_portal(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    app.get("/").acting_as(&contact).await.assert_redirect_to("/portal");

    Ok(())
}
