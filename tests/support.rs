use app::models::Client;
use app::testing::{contact_of, owner};
use laravel::testing::prelude::*;
use tradehall_support::models::{Status, Ticket};

#[laravel::test]
async fn contacts_open_tickets_from_the_portal(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    app.post("/portal/tickets")
        .acting_as(&contact)
        .form([
            ("subject", "Email is down"),
            ("body", "Nobody can send email."),
            ("priority", "urgent"),
        ])
        .await
        .assert_redirect();

    let ticket = Ticket::first_where(Ticket::client_id.eq(client.id))
        .await?
        .expect("a ticket");
    assert_eq!(ticket.status, Status::Open);
    app.assert_database_has(
        "ticket_replies",
        json!({ "ticket_id": ticket.id, "body": "Nobody can send email." }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn a_staff_reply_waits_on_the_client_and_a_client_reply_reopens(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let (client, contact, ticket) = ticket().await?;
    let _ = client;

    app.post(format!("/tickets/{}/replies", ticket.id))
        .acting_as(&staff)
        .form([("body", "Try restarting the router.")])
        .await
        .assert_redirect();

    assert_eq!(Ticket::find_or_fail(ticket.id).await?.status, Status::Waiting);

    app.post(format!("/portal/tickets/{}/replies", ticket.id))
        .acting_as(&contact)
        .form([("body", "Still down.")])
        .await
        .assert_redirect();

    assert_eq!(Ticket::find_or_fail(ticket.id).await?.status, Status::Open);

    Ok(())
}

#[laravel::test]
async fn internal_notes_stay_out_of_the_portal(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let (_, contact, ticket) = ticket().await?;

    app.post(format!("/tickets/{}/replies", ticket.id))
        .acting_as(&staff)
        .form([("body", "Their ISP owes us a call back."), ("internal", "true")])
        .await
        .assert_redirect();

    assert_eq!(Ticket::find_or_fail(ticket.id).await?.status, Status::Open);

    app.get(format!("/portal/tickets/{}", ticket.id))
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("replies", 1);

    app.get(format!("/tickets/{}", ticket.id))
        .acting_as(&staff)
        .await
        .assert_inertia()
        .has_count("replies", 2);

    Ok(())
}

#[laravel::test]
async fn contacts_cannot_see_other_clients_tickets(app: Application) -> laravel::Result<()> {
    let (_, _, ticket) = ticket().await?;
    let stranger = contact_of(&Client::factory().create().await?).await?;

    app.get(format!("/portal/tickets/{}", ticket.id))
        .acting_as(&stranger)
        .await
        .assert_not_found();
    app.post(format!("/portal/tickets/{}/replies", ticket.id))
        .acting_as(&stranger)
        .form([("body", "Hello?")])
        .await
        .assert_not_found();
    app.get(format!("/tickets/{}", ticket.id))
        .acting_as(&stranger)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn tickets_can_only_be_assigned_to_staff(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let (_, contact, ticket) = ticket().await?;
    let contact_id = contact.id.to_string();
    let staff_id = staff.id.to_string();

    app.patch(format!("/tickets/{}", ticket.id))
        .acting_as(&staff)
        .from(&format!("/tickets/{}", ticket.id))
        .form([
            ("status", "open"),
            ("priority", "high"),
            ("assignee_id", contact_id.as_str()),
        ])
        .await
        .assert_redirect_back_with_errors(&["assignee_id"]);

    app.patch(format!("/tickets/{}", ticket.id))
        .acting_as(&staff)
        .form([
            ("status", "closed"),
            ("priority", "high"),
            ("assignee_id", staff_id.as_str()),
        ])
        .await
        .assert_redirect();

    let ticket = Ticket::find_or_fail(ticket.id).await?;
    assert_eq!(ticket.status, Status::Closed);
    assert_eq!(ticket.assignee_id, Some(staff.id));

    Ok(())
}

async fn ticket() -> laravel::Result<(Client, app::models::User, Ticket)> {
    use tradehall_support::conversation;
    use tradehall_support::models::Priority;

    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let ticket = conversation::open(
        client.id,
        &contact,
        "Wi-Fi drops".to_owned(),
        "It keeps dropping.".to_owned(),
        Priority::Normal,
    )
    .await?;

    Ok((client, contact, ticket))
}
