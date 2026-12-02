use app::models::{Client, User};
use app::testing::{contact_of, owner};
use laravel::mail;
use laravel::model::{create, update};
use laravel::numeric::Decimal;
use laravel::testing::prelude::*;
use tradehall_invoicing::billing::{self as invoicing, Draft, Line};
use tradehall_invoicing::mail::{InvoiceIssuedMail, ReceiptMail};
use tradehall_invoicing::models::Invoice;
use tradehall_support::conversation;
use tradehall_support::mail::{ClientReplyMail, StaffUpdateMail};
use tradehall_support::models::{Priority, Ticket};

#[laravel::test]
async fn issuing_an_invoice_emails_the_clients_contacts(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let mail = mail::fake();

    let invoice = invoice_for(&client).await?;

    mail.assert_queued_where::<InvoiceIssuedMail>(|queued| {
        queued.has_to(&contact.email)
            && queued.mailable().number == invoice.number
            && queued.subject().starts_with(&format!("Invoice {}", invoice.number))
    });
    app.assert_database_has(
        "activities",
        json!({ "client_id": client.id, "module": "invoicing", "visible_to_client": true }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn a_client_without_contacts_gets_email_at_its_own_address(app: Application) -> laravel::Result<()> {
    let client = create!(Client {
        name: "Hudsonville Hardware",
        email: "office@hardware.test",
    })
    .await?;
    let mail = mail::fake();

    invoice_for(&client).await?;

    mail.assert_queued_where::<InvoiceIssuedMail>(|queued| queued.has_to("office@hardware.test"));
    let _ = app;

    Ok(())
}

#[laravel::test]
async fn recording_a_payment_sends_a_receipt(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let invoice = invoice_for(&client).await?;
    let mail = mail::fake();

    app.post(format!("/invoices/{}/payment", invoice.id))
        .acting_as(&staff)
        .await
        .assert_redirect();

    mail.assert_queued_where::<ReceiptMail>(|queued| queued.has_to(&contact.email));

    Ok(())
}

#[laravel::test]
async fn staff_replies_email_the_contact_who_opened_the_ticket(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let (client, contact, ticket) = ticket().await?;
    contact_of(&client).await?;
    let mail = mail::fake();

    app.post(format!("/tickets/{}/replies", ticket.id))
        .acting_as(&staff)
        .form([("body", "Try restarting the router.")])
        .await
        .assert_redirect();

    mail.assert_queued_times::<ClientReplyMail>(1);
    mail.assert_queued_where::<ClientReplyMail>(|queued| {
        queued.has_to(&contact.email) && queued.mailable().body == "Try restarting the router."
    });

    Ok(())
}

#[laravel::test]
async fn internal_notes_email_nobody(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let (_, _, ticket) = ticket().await?;
    let mail = mail::fake();

    app.post(format!("/tickets/{}/replies", ticket.id))
        .acting_as(&staff)
        .form([("body", "Their ISP is flaky."), ("internal", "true")])
        .await
        .assert_redirect();

    mail.assert_nothing_sent();

    Ok(())
}

#[laravel::test]
async fn client_replies_email_the_assignee(app: Application) -> laravel::Result<()> {
    let assignee = owner().await?;
    let (_, contact, mut ticket) = ticket().await?;
    update!(ticket {
        assignee_id: assignee.id
    })
    .await?;
    let mail = mail::fake();

    app.post(format!("/portal/tickets/{}/replies", ticket.id))
        .acting_as(&contact)
        .form([("body", "Still down.")])
        .await
        .assert_redirect();

    mail.assert_queued_where::<StaffUpdateMail>(|queued| queued.has_to(&assignee.email) && !queued.mailable().opened);

    Ok(())
}

#[laravel::test]
async fn the_client_page_shows_every_modules_activity(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let (client, contact, _) = ticket().await?;
    invoice_for(&client).await?;

    app.get(format!("/clients/{}", client.id))
        .acting_as(&staff)
        .await
        .assert_inertia()
        .has_count("activities", 2);

    app.get("/portal")
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("activities", 2);

    Ok(())
}

async fn invoice_for(client: &Client) -> laravel::Result<Invoice> {
    let today = laravel::now().date();

    invoicing::issue(Draft {
        client_id: client.id,
        issued_on: today,
        due_on: today,
        notes: None,
        lines: vec![Line {
            description: "Support block".to_owned(),
            quantity: decimal("1"),
            unit_price: decimal("150.00"),
            billable_item_id: None,
        }],
    })
    .await
}

async fn ticket() -> laravel::Result<(Client, User, Ticket)> {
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

fn decimal(value: &str) -> Decimal {
    value.parse().expect("a valid decimal")
}
