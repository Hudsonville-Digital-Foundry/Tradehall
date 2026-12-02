//! Collecting invoices through Stripe: hosted Checkout, saved cards, and autopay.

use laravel::model::{create, update};
use laravel::numeric::Decimal;
use laravel::url;
use serde_json::Value;
use tradehall_core::activity::{self, Entry};
use tradehall_core::models::{Client, User};
use tradehall_invoicing::billing;
use tradehall_invoicing::models::Invoice;

use crate::StripeConfig;
use crate::api::{self, param};
use crate::models::{PaymentKind, PaymentStatus, StripeCustomer, StripePayment};

/// The client's Stripe customer, created on first use.
pub async fn customer_for(client_id: i64) -> laravel::Result<StripeCustomer> {
    if let Some(customer) = StripeCustomer::first_where(StripeCustomer::client_id.eq(client_id)).await? {
        return Ok(customer);
    }

    let client = Client::find_or_fail(client_id).await?;
    let mut params = vec![
        param("name", &client.name),
        param("metadata[tradehall_client_id]", client.id),
    ];

    if let Some(email) = &client.email {
        params.push(param("email", email));
    }

    let customer = api::post_ok("/customers", params).await?;

    create!(StripeCustomer {
        client_id,
        customer_id: id_of(&customer)?,
    })
    .await
}

/// Starts a hosted Checkout page for the invoice and returns its URL.
///
/// Checkout offers to save the card and pre-fills cards saved before. When the client has autopay
/// on, the card is saved for off-session use so later invoices can be charged automatically.
pub async fn start_checkout(invoice: &Invoice) -> laravel::Result<String> {
    let customer = customer_for(invoice.client_id).await?;
    let currency = laravel::config().section::<StripeConfig>().currency.clone();
    let return_url = url::to(&format!("/portal/invoices/{}", invoice.id));

    let mut params = vec![
        param("mode", "payment"),
        param("customer", &customer.customer_id),
        param("client_reference_id", invoice.id),
        param("metadata[tradehall_invoice_id]", invoice.id),
        param("line_items[0][quantity]", 1),
        param("line_items[0][price_data][currency]", &currency),
        param("line_items[0][price_data][unit_amount]", cents(&invoice.total)?),
        param(
            "line_items[0][price_data][product_data][name]",
            format!("Invoice {}", invoice.number),
        ),
        param("payment_intent_data[metadata][tradehall_invoice_id]", invoice.id),
        param("saved_payment_method_options[payment_method_save]", "enabled"),
        param(
            "success_url",
            format!(
                "{}?session_id={{CHECKOUT_SESSION_ID}}",
                url::to(&format!("/portal/invoices/{}/checkout", invoice.id))
            ),
        ),
        param("cancel_url", return_url),
    ];

    if customer.autopay {
        params.push(param("payment_intent_data[setup_future_usage]", "off_session"));
    }

    let session = api::post_ok("/checkout/sessions", params).await?;

    create!(StripePayment {
        invoice_id: invoice.id,
        kind: PaymentKind::Checkout,
        stripe_id: id_of(&session)?,
        amount: invoice.total.clone(),
    })
    .await?;

    session["url"]
        .as_str()
        .map(str::to_owned)
        .ok_or_else(|| laravel::abort_with(502, "Stripe didn't return a Checkout URL."))
}

/// Settles a Checkout Session once Stripe reports it paid. Safe to call from both the return page
/// and the webhook.
pub async fn settle_checkout(session: &Value) -> laravel::Result<Option<Invoice>> {
    if session["payment_status"].as_str() != Some("paid") {
        return Ok(None);
    }

    let Some(mut payment) = StripePayment::first_where(StripePayment::stripe_id.eq(id_of(session)?)).await? else {
        return Ok(None);
    };

    settle(&mut payment).await.map(Some)
}

/// Settles an autopay PaymentIntent once Stripe reports it succeeded.
pub async fn settle_payment_intent(intent: &Value) -> laravel::Result<Option<Invoice>> {
    if intent["status"].as_str() != Some("succeeded") {
        return Ok(None);
    }

    let Some(mut payment) = StripePayment::first_where(StripePayment::stripe_id.eq(id_of(intent)?)).await? else {
        return Ok(None);
    };

    settle(&mut payment).await.map(Some)
}

async fn settle(payment: &mut StripePayment) -> laravel::Result<Invoice> {
    let mut invoice = Invoice::find_or_fail(payment.invoice_id).await?;

    if payment.status != PaymentStatus::Succeeded {
        update!(payment {
            status: PaymentStatus::Succeeded
        })
        .await?;

        if !invoice.is_paid() {
            billing::mark_paid(&mut invoice).await?;

            activity::record(Entry {
                client_id: invoice.client_id,
                user_id: None,
                module: "stripe",
                description: match payment.kind {
                    PaymentKind::Checkout => format!("{} paid online by card", invoice.number),
                    PaymentKind::Autopay => format!("{} paid automatically with the card on file", invoice.number),
                },
                url: Some(format!("/invoices/{}", invoice.id)),
                visible_to_client: true,
            })
            .await?;
        }
    }

    Ok(invoice)
}

/// Charges the client's most recently saved card for the invoice, when the client turned on
/// autopay. A decline leaves the invoice open for the client to pay by hand.
pub async fn autopay(invoice: &Invoice) -> laravel::Result<()> {
    let Some(customer) = StripeCustomer::first_where(StripeCustomer::client_id.eq(invoice.client_id)).await? else {
        return Ok(());
    };

    if !customer.autopay || invoice.is_paid() {
        return Ok(());
    }

    let Some(card) = cards(&customer).await?.into_iter().next() else {
        return record_failure(invoice, &format!("autopay-{}", invoice.id), "There's no saved card.").await;
    };

    let currency = laravel::config().section::<StripeConfig>().currency.clone();
    let key = format!("tradehall-autopay-invoice-{}", invoice.id);

    let result = api::post(
        "/payment_intents",
        vec![
            param("amount", cents(&invoice.total)?),
            param("currency", currency),
            param("customer", &customer.customer_id),
            param("payment_method", &card.id),
            param("off_session", "true"),
            param("confirm", "true"),
            param("description", format!("Invoice {}", invoice.number)),
            param("metadata[tradehall_invoice_id]", invoice.id),
        ],
        Some(&key),
    )
    .await?;

    match result {
        Ok(intent) => {
            let mut payment = create!(StripePayment {
                invoice_id: invoice.id,
                kind: PaymentKind::Autopay,
                stripe_id: id_of(&intent)?,
                amount: invoice.total.clone(),
            })
            .await?;

            if intent["status"].as_str() == Some("succeeded") {
                settle(&mut payment).await?;
            }

            Ok(())
        }
        Err(error) => {
            let stripe_id = error.body["error"]["payment_intent"]["id"]
                .as_str()
                .map(str::to_owned)
                .unwrap_or(key);

            record_failure(invoice, &stripe_id, &error.message).await
        }
    }
}

async fn record_failure(invoice: &Invoice, stripe_id: &str, message: &str) -> laravel::Result<()> {
    if StripePayment::first_where(StripePayment::stripe_id.eq(stripe_id))
        .await?
        .is_some()
    {
        return Ok(());
    }

    create!(StripePayment {
        invoice_id: invoice.id,
        kind: PaymentKind::Autopay,
        stripe_id,
        amount: invoice.total.clone(),
        status: PaymentStatus::Failed,
        failure_message: message,
    })
    .await?;

    activity::record(Entry {
        client_id: invoice.client_id,
        user_id: None,
        module: "stripe",
        description: format!("Automatic payment for {} failed: {}", invoice.number, message),
        url: Some(format!("/invoices/{}", invoice.id)),
        visible_to_client: true,
    })
    .await?;

    Ok(())
}

pub async fn set_autopay(client_id: i64, enabled: bool, by: &User) -> laravel::Result<StripeCustomer> {
    let mut customer = customer_for(client_id).await?;

    if enabled {
        update!(customer {
            autopay: true,
            autopay_enabled_at: laravel::now(),
            autopay_enabled_by: by.id,
        })
        .await?;
    } else {
        update!(customer { autopay: false }).await?;
    }

    Ok(customer)
}

/// Opens Stripe's hosted customer portal, where the client adds, removes, and updates cards.
pub async fn manage_cards_url(client_id: i64) -> laravel::Result<String> {
    let customer = customer_for(client_id).await?;

    let session = api::post_ok(
        "/billing_portal/sessions",
        vec![
            param("customer", &customer.customer_id),
            param("return_url", url::to("/portal/billing")),
        ],
    )
    .await?;

    session["url"]
        .as_str()
        .map(str::to_owned)
        .ok_or_else(|| laravel::abort_with(502, "Stripe didn't return a portal URL."))
}

#[derive(Clone, Debug, serde::Serialize)]
pub struct Card {
    pub id: String,
    pub brand: String,
    pub last4: String,
    pub exp_month: i64,
    pub exp_year: i64,
}

/// The customer's saved cards, newest first.
pub async fn cards(customer: &StripeCustomer) -> laravel::Result<Vec<Card>> {
    let list = api::get_ok(
        &format!("/customers/{}/payment_methods", customer.customer_id),
        vec![param("type", "card"), param("limit", 10)],
    )
    .await?;

    Ok(list["data"]
        .as_array()
        .map(|methods| {
            methods
                .iter()
                .map(|method| Card {
                    id: method["id"].as_str().unwrap_or_default().to_owned(),
                    brand: method["card"]["brand"].as_str().unwrap_or("card").to_owned(),
                    last4: method["card"]["last4"].as_str().unwrap_or_default().to_owned(),
                    exp_month: method["card"]["exp_month"].as_i64().unwrap_or_default(),
                    exp_year: method["card"]["exp_year"].as_i64().unwrap_or_default(),
                })
                .collect()
        })
        .unwrap_or_default())
}

/// Stripe amounts are integers in the currency's smallest unit.
fn cents(amount: &Decimal) -> laravel::Result<i64> {
    (amount.clone() * Decimal::from(100_isize))
        .round(0)
        .to_string()
        .split('.')
        .next()
        .and_then(|whole| whole.parse().ok())
        .ok_or_else(|| laravel::abort_with(500, "The invoice total isn't a valid amount."))
}

fn id_of(object: &Value) -> laravel::Result<String> {
    object["id"]
        .as_str()
        .map(str::to_owned)
        .ok_or_else(|| laravel::abort_with(502, "Stripe returned an object without an ID."))
}
