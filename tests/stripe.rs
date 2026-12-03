use app::models::{Client, User};
use app::testing::{contact_of, owner};
use laravel::http::Method;
use laravel::http::client;
use laravel::mail;
use laravel::model::create;
use laravel::numeric::Decimal;
use laravel::testing::prelude::*;
use tradehall_invoicing::billing::{self as invoicing, Draft, Line};
use tradehall_invoicing::mail::ReceiptMail;
use tradehall_invoicing::models::Invoice;
use tradehall_stripe::models::{PaymentStatus, StripeCustomer, StripePayment};
use tradehall_stripe::webhook;

#[laravel::test]
async fn open_invoices_offer_online_payment_in_the_portal(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let mut invoice = invoice_for(&client).await?;
    let path = format!("/portal/invoices/{}", invoice.id);

    app.get(&path).acting_as(&contact).await.assert_inertia().equals(
        "actions",
        json!([{ "label": "Pay online", "href": format!("/portal/invoices/{}/checkout", invoice.id) }]),
    );

    invoicing::mark_paid(&mut invoice).await?;
    app.get(&path)
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("actions", 0);

    Ok(())
}

#[laravel::test]
async fn paying_online_sends_the_client_to_stripe_checkout(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let invoice = invoice_for(&client).await?;
    let http = stripe();

    app.post(format!("/portal/invoices/{}/checkout", invoice.id))
        .acting_as(&contact)
        .header("X-Inertia", "true")
        .await
        .assert_status(409)
        .assert_header("x-inertia-location", "https://checkout.stripe.com/c/pay/cs_test_123");

    http.assert_sent(|request| {
        request.url().ends_with("/v1/customers") && form(request).contains("metadata[tradehall_client_id]")
    });
    http.assert_sent(|request| {
        let body = form(request);
        request.method() == Method::POST
            && request.url().ends_with("/v1/checkout/sessions")
            && body.contains("customer=cus_123")
            && body.contains("line_items[0][price_data][unit_amount]=15000")
            && body.contains("saved_payment_method_options[payment_method_save]=enabled")
            && !body.contains("setup_future_usage")
    });
    assert!(
        StripeCustomer::first_where(StripeCustomer::client_id.eq(client.id))
            .await?
            .is_some()
    );
    app.assert_database_has(
        "stripe_payments",
        json!({ "invoice_id": invoice.id, "stripe_id": "cs_test_123" }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn returning_from_checkout_marks_the_invoice_paid(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let invoice = invoice_for(&client).await?;
    let _http = stripe_paying(invoice.id);
    let mail = mail::fake();

    app.post(format!("/portal/invoices/{}/checkout", invoice.id))
        .acting_as(&contact)
        .await;

    app.get(format!(
        "/portal/invoices/{}/checkout?session_id=cs_test_123",
        invoice.id
    ))
    .acting_as(&contact)
    .await
    .assert_redirect_to(format!("/portal/invoices/{}", invoice.id));

    assert!(Invoice::find_or_fail(invoice.id).await?.is_paid());
    mail.assert_queued::<ReceiptMail>();
    app.assert_database_has("activities", json!({ "client_id": client.id, "module": "stripe" }))
        .await;

    Ok(())
}

#[laravel::test]
async fn a_signed_webhook_settles_the_payment(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let invoice = invoice_for(&client).await?;
    let _http = stripe();

    app.post(format!("/portal/invoices/{}/checkout", invoice.id))
        .acting_as(&contact)
        .await;

    let event = json!({
        "type": "checkout.session.completed",
        "data": { "object": { "id": "cs_test_123", "payment_status": "paid" } },
    })
    .to_string();

    app.post("/stripe/webhook")
        .header("stripe-signature", "t=1,v1=00")
        .header("content-type", "application/json")
        .body(event.clone())
        .await
        .assert_status(400);
    assert!(!Invoice::find_or_fail(invoice.id).await?.is_paid());

    let signature = webhook::sign(
        event.as_bytes(),
        "whsec_tradehall",
        laravel::now().timestamp().as_second(),
    );

    app.post("/stripe/webhook")
        .header("stripe-signature", signature.as_str())
        .header("content-type", "application/json")
        .body(event)
        .await
        .assert_ok();

    assert!(Invoice::find_or_fail(invoice.id).await?.is_paid());
    let payment = StripePayment::first_where(StripePayment::stripe_id.eq("cs_test_123"))
        .await?
        .expect("a payment");
    assert_eq!(payment.status, PaymentStatus::Succeeded);

    Ok(())
}

#[test]
fn stale_or_forged_signatures_are_rejected() {
    let payload = br#"{"type":"ping"}"#;
    let signature = webhook::sign(payload, "whsec_tradehall", 1_000);

    assert!(webhook::verify(payload, &signature, "whsec_tradehall", 1_100));
    assert!(!webhook::verify(payload, &signature, "whsec_tradehall", 2_000));
    assert!(!webhook::verify(payload, &signature, "whsec_other", 1_100));
    assert!(!webhook::verify(
        br#"{"type":"pong"}"#,
        &signature,
        "whsec_tradehall",
        1_100
    ));
}

#[laravel::test]
async fn autopay_charges_the_saved_card_for_new_invoices(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let http = stripe();

    app.put("/portal/billing/autopay")
        .acting_as(&contact)
        .form([("enabled", "true")])
        .await
        .assert_redirect();

    let customer = StripeCustomer::first_where(StripeCustomer::client_id.eq(client.id))
        .await?
        .expect("a customer");
    assert!(customer.autopay);
    assert_eq!(customer.autopay_enabled_by, Some(contact.id));

    let invoice = invoice_for(&client).await?;

    http.assert_sent(|request| {
        let body = form(request);
        request.url().ends_with("/v1/payment_intents")
            && body.contains("payment_method=pm_card_visa")
            && body.contains("off_session=true")
            && body.contains("amount=15000")
            && request.header("idempotency-key") == Some(format!("tradehall-autopay-invoice-{}", invoice.id).as_str())
    });
    assert!(Invoice::find_or_fail(invoice.id).await?.is_paid());

    Ok(())
}

#[laravel::test]
async fn a_declined_autopay_leaves_the_invoice_open(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let _http = stripe_with(
        0,
        "api.stripe.com/v1/payment_intents",
        client::response().status(402).json(json!({
            "error": {
                "type": "card_error",
                "message": "Your card was declined.",
                "payment_intent": { "id": "pi_declined" },
            }
        })),
    );

    app.put("/portal/billing/autopay")
        .acting_as(&contact)
        .form([("enabled", "true")])
        .await;

    let invoice = invoice_for(&client).await?;

    assert!(!Invoice::find_or_fail(invoice.id).await?.is_paid());
    app.assert_database_has(
        "stripe_payments",
        json!({ "invoice_id": invoice.id, "stripe_id": "pi_declined", "status": "failed", "failure_message": "Your card was declined." }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn clients_without_autopay_are_never_charged(app: Application) -> laravel::Result<()> {
    let (client, _) = client_with_contact().await?;
    let http = stripe();

    invoice_for(&client).await?;

    http.assert_nothing_sent();
    let _ = app;

    Ok(())
}

#[laravel::test]
async fn contacts_only_pay_their_own_invoices(app: Application) -> laravel::Result<()> {
    let (client, _) = client_with_contact().await?;
    let invoice = invoice_for(&client).await?;
    let (_, stranger) = client_with_contact().await?;
    let http = stripe();

    app.post(format!("/portal/invoices/{}/checkout", invoice.id))
        .acting_as(&stranger)
        .await
        .assert_not_found();
    app.get("/portal/billing")
        .acting_as(&owner().await?)
        .await
        .assert_not_found();
    http.assert_nothing_sent();

    Ok(())
}

#[laravel::test]
async fn the_billing_page_lists_saved_cards(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let _http = stripe();
    create!(StripeCustomer {
        client_id: client.id,
        customer_id: "cus_123",
    })
    .await?;

    app.get("/portal/billing")
        .acting_as(&contact)
        .await
        .assert_inertia()
        .equals("configured", json!(true))
        .equals("autopay", json!(false))
        .equals("cards.0.last4", json!("4242"));

    Ok(())
}

/// A faked Stripe that accepts everything.
fn stripe() -> client::HttpFake {
    stripe_paying(0)
}

/// A faked Stripe whose Checkout Session `cs_test_123` paid the given invoice.
fn stripe_paying(invoice_id: i64) -> client::HttpFake {
    stripe_with(
        invoice_id,
        "api.stripe.com/v1/payment_intents",
        json!({ "id": "pi_123", "status": "succeeded" }),
    )
}

fn stripe_with(invoice_id: i64, payment_intents: &str, intent: impl Into<client::FakeHandler>) -> client::HttpFake {
    client::fake()
        .with(payment_intents, intent)
        .with("api.stripe.com/v1/customers/*/payment_methods*", json!({
            "data": [{ "id": "pm_card_visa", "card": { "brand": "visa", "last4": "4242", "exp_month": 12, "exp_year": 2030 } }],
        }))
        .with("api.stripe.com/v1/customers", json!({ "id": "cus_123" }))
        .with("api.stripe.com/v1/checkout/sessions/cs_test_123*", json!({
            "id": "cs_test_123",
            "payment_status": "paid",
            "metadata": { "tradehall_invoice_id": invoice_id.to_string() },
        }))
        .with("api.stripe.com/v1/checkout/sessions", json!({
            "id": "cs_test_123",
            "url": "https://checkout.stripe.com/c/pay/cs_test_123",
        }))
        .with("api.stripe.com/v1/billing_portal/sessions", json!({ "url": "https://billing.stripe.com/p/session/test" }))
        .prevent_stray_requests()
}

fn form(request: &client::Request) -> String {
    let body = String::from_utf8_lossy(request.body()).into_owned();

    body.replace("%5B", "[")
        .replace("%5D", "]")
        .replace("%7B", "{")
        .replace("%7D", "}")
}

async fn client_with_contact() -> laravel::Result<(Client, User)> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    Ok((client, contact))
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
            quantity: "1".parse::<Decimal>().expect("a decimal"),
            unit_price: "150.00".parse::<Decimal>().expect("a decimal"),
            billable_item_id: None,
        }],
    })
    .await
}

fn app_without_stripe() -> Application {
    app::testing::configure().with_env("STRIPE_SECRET", "").create()
}

#[laravel::test(app = app_without_stripe)]
async fn without_a_secret_key_online_payment_is_hidden(app: Application) -> laravel::Result<()> {
    let (client, contact) = client_with_contact().await?;
    let invoice = invoice_for(&client).await?;

    app.get(format!("/portal/invoices/{}", invoice.id))
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("actions", 0)
        .has_count("navigation", 5);
    app.get("/portal/billing")
        .acting_as(&contact)
        .await
        .assert_inertia()
        .equals("configured", json!(false));

    Ok(())
}
