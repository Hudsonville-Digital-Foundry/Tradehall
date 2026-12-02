use app::models::Client;
use app::testing::staff_with;
use laravel::testing::prelude::*;
use tradehall_core::billing;

#[laravel::test]
async fn logging_time_hands_it_to_billing(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["timesheets.time.log"]).await?;
    let client = Client::factory().create().await?;

    app.post(format!("/clients/{}/time", client.id))
        .acting_as(&user)
        .form([
            ("worked_on", "2026-12-01"),
            ("hours", "1.50"),
            ("description", "Printer driver rollout"),
        ])
        .await
        .assert_redirect();

    let items = billing::unbilled(client.id).await?;
    assert_eq!(items.len(), 1);
    assert_eq!(items[0].source, "timesheets");
    assert_eq!(items[0].amount(), "187.50".parse().expect("a decimal"));

    app.assert_database_has(
        "time_entries",
        json!({ "client_id": client.id, "billable_item_id": items[0].id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn hours_must_be_reasonable(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["timesheets.time.log"]).await?;
    let client = Client::factory().create().await?;

    app.post(format!("/clients/{}/time", client.id))
        .acting_as(&user)
        .from(&format!("/clients/{}/time", client.id))
        .form([
            ("worked_on", "2026-12-01"),
            ("hours", "30"),
            ("description", "Too long a day"),
        ])
        .await
        .assert_redirect_back_with_errors(&["hours"]);

    Ok(())
}

#[laravel::test]
async fn logging_time_needs_permission(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["clients.view"]).await?;
    let client = Client::factory().create().await?;

    app.get(format!("/clients/{}/time", client.id))
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}
