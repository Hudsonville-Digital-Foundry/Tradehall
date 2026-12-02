use app::models::Client;
use app::testing::{contact_of, owner, staff_with};
use laravel::numeric::Decimal;
use laravel::testing::prelude::*;
use tradehall_core::billing::{self, NewItem};
use tradehall_invoicing::models::{Invoice, Status};

#[laravel::test]
async fn issuing_an_invoice_totals_its_lines(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;
    let client_id = client.id.to_string();

    app.post("/invoices")
        .acting_as(&user)
        .form([
            ("client_id", client_id.as_str()),
            ("issued_on", "2026-12-01"),
            ("due_on", "2026-12-31"),
            ("lines[0][description]", "Managed IT, 5 seats"),
            ("lines[0][quantity]", "5"),
            ("lines[0][unit_price]", "45.00"),
            ("lines[1][description]", "Firewall license"),
            ("lines[1][quantity]", "1"),
            ("lines[1][unit_price]", "19.99"),
        ])
        .await
        .assert_redirect();

    let invoice = Invoice::first_where(Invoice::client_id.eq(client.id))
        .await?
        .expect("an invoice");

    assert_eq!(invoice.total, decimal("244.99"));
    assert_eq!(invoice.status, Status::Open);
    app.assert_database_count("invoice_lines", 2).await;

    Ok(())
}

#[laravel::test]
async fn an_invoice_needs_at_least_one_line(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;
    let client_id = client.id.to_string();

    app.post("/invoices")
        .acting_as(&user)
        .from("/invoices/create")
        .form([
            ("client_id", client_id.as_str()),
            ("issued_on", "2026-12-01"),
            ("due_on", "2026-11-01"),
        ])
        .await
        .assert_redirect_back_with_errors(&["lines", "due_on"]);

    Ok(())
}

#[laravel::test]
async fn viewers_cannot_issue_invoices(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["invoicing.invoices.view"]).await?;

    app.get("/invoices").acting_as(&user).await.assert_ok();
    app.get("/invoices/create").acting_as(&user).await.assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn recording_a_payment_marks_the_invoice_paid(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let invoice = invoice_for(&Client::factory().create().await?).await?;

    app.post(format!("/invoices/{}/payment", invoice.id))
        .acting_as(&user)
        .await
        .assert_redirect();

    let invoice = Invoice::find_or_fail(invoice.id).await?;
    assert!(invoice.is_paid());
    assert!(invoice.paid_at.is_some());

    Ok(())
}

#[laravel::test]
async fn unbilled_work_from_other_modules_becomes_an_invoice(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;

    for (description, hours) in [("Printer rollout", "1.50"), ("Switch swap", "2.00")] {
        billing::record(NewItem {
            client_id: client.id,
            source: "timesheets",
            description: description.to_owned(),
            quantity: decimal(hours),
            unit_price: decimal("100.00"),
        })
        .await?;
    }

    app.post(format!("/clients/{}/invoices", client.id))
        .acting_as(&user)
        .await
        .assert_redirect();

    let invoice = Invoice::first_where(Invoice::client_id.eq(client.id))
        .await?
        .expect("an invoice");
    assert_eq!(invoice.total, decimal("350.00"));
    assert!(billing::unbilled(client.id).await?.is_empty());

    app.assert_database_has(
        "billable_items",
        json!({ "description": "Switch swap", "billed_reference": invoice.number }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn contacts_only_see_their_own_invoices(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let other = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let mine = invoice_for(&client).await?;
    let theirs = invoice_for(&other).await?;

    app.get("/portal/invoices")
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("invoices", 1)
        .equals("invoices.0.number", mine.number.as_str());

    app.get(format!("/portal/invoices/{}", mine.id))
        .acting_as(&contact)
        .await
        .assert_ok();
    app.get(format!("/portal/invoices/{}", theirs.id))
        .acting_as(&contact)
        .await
        .assert_not_found();
    app.get(format!("/invoices/{}", mine.id))
        .acting_as(&contact)
        .await
        .assert_forbidden();

    Ok(())
}

async fn invoice_for(client: &Client) -> laravel::Result<Invoice> {
    use tradehall_invoicing::billing::{Draft, Line, issue};

    let today = laravel::now().date();

    issue(Draft {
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

fn decimal(value: &str) -> Decimal {
    value.parse().expect("a valid decimal")
}

#[laravel::test]
async fn invoices_print_for_staff_and_their_own_client(app: Application) -> laravel::Result<()> {
    let staff = staff_with(&["invoicing.invoices.view"]).await?;
    let client = laravel::model::create!(Client {
        name: "Main Street Bakery"
    })
    .await?;
    let contact = contact_of(&client).await?;
    let invoice = invoice_for(&client).await?;
    let path = format!("/invoices/{}/print", invoice.id);

    app.get(&path)
        .acting_as(&staff)
        .await
        .assert_ok()
        .assert_see(&invoice.number)
        .assert_see("Main Street Bakery")
        .assert_see("Support block");
    app.get(&path).acting_as(&contact).await.assert_ok();

    let stranger = contact_of(&Client::factory().create().await?).await?;
    app.get(&path).acting_as(&stranger).await.assert_not_found();
    let outsider = staff_with(&["clients.view"]).await?;
    app.get(&path).acting_as(&outsider).await.assert_forbidden();

    Ok(())
}
