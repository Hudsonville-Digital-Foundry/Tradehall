//! Verifying and handling Stripe's webhook events.

use hmac::{Hmac, KeyInit, Mac};
use serde_json::Value;
use sha2::Sha256;

use crate::payments;

/// How old a signed event may be, to limit replays.
const TOLERANCE_SECONDS: i64 = 300;

/// Checks a `Stripe-Signature` header against the raw payload, as Stripe documents it: an HMAC
/// SHA-256 of `"{timestamp}.{payload}"` keyed with the endpoint's signing secret.
pub fn verify(payload: &[u8], header: &str, secret: &str, now: i64) -> bool {
    let mut timestamp = None;
    let mut signatures = Vec::new();

    for part in header.split(',') {
        match part.split_once('=') {
            Some(("t", value)) => timestamp = value.parse::<i64>().ok(),
            Some(("v1", value)) => signatures.push(value),
            _ => {}
        }
    }

    let Some(timestamp) = timestamp else {
        return false;
    };

    if secret.is_empty() || (now - timestamp).abs() > TOLERANCE_SECONDS {
        return false;
    }

    signatures.into_iter().any(|signature| {
        let Ok(expected) = hex::decode(signature) else {
            return false;
        };
        let Ok(mut mac) = Hmac::<Sha256>::new_from_slice(secret.as_bytes()) else {
            return false;
        };

        mac.update(timestamp.to_string().as_bytes());
        mac.update(b".");
        mac.update(payload);
        mac.verify_slice(&expected).is_ok()
    })
}

/// Signs a payload the way Stripe does, for tests and local tooling.
pub fn sign(payload: &[u8], secret: &str, timestamp: i64) -> String {
    let mut mac = Hmac::<Sha256>::new_from_slice(secret.as_bytes()).expect("HMAC takes a key of any length");
    mac.update(timestamp.to_string().as_bytes());
    mac.update(b".");
    mac.update(payload);

    format!("t={timestamp},v1={}", hex::encode(mac.finalize().into_bytes()))
}

pub async fn handle(event: &Value) -> laravel::Result<()> {
    let object = &event["data"]["object"];

    match event["type"].as_str() {
        Some("checkout.session.completed" | "checkout.session.async_payment_succeeded") => {
            payments::settle_checkout(object).await?;
        }
        Some("payment_intent.succeeded") => {
            payments::settle_payment_intent(object).await?;
        }
        _ => {}
    }

    Ok(())
}
