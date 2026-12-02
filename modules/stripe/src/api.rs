//! A thin client for the handful of Stripe endpoints Tradehall uses. It goes through Laravel's
//! HTTP client, so tests fake Stripe with `client::fake()`.

use laravel::http::client;
use serde_json::Value;

use crate::StripeConfig;

const BASE: &str = "https://api.stripe.com/v1";

pub type Params = Vec<(String, String)>;

pub fn param(key: &str, value: impl ToString) -> (String, String) {
    (key.to_owned(), value.to_string())
}

/// A request Stripe refused, with Stripe's own message.
#[derive(Debug)]
pub struct StripeError {
    pub status: u16,
    pub message: String,
    pub body: Value,
}

pub async fn post(
    path: &str,
    params: Params,
    idempotency_key: Option<&str>,
) -> laravel::Result<Result<Value, StripeError>> {
    let mut request = client::post(format!("{BASE}{path}")).token(secret()?).form(params);

    if let Some(key) = idempotency_key {
        request = request.header("Idempotency-Key", key);
    }

    read(request.await?)
}

pub async fn get(path: &str, query: Params) -> laravel::Result<Result<Value, StripeError>> {
    read(
        client::get(format!("{BASE}{path}"))
            .token(secret()?)
            .query(query)
            .await?,
    )
}

/// Like `post`, but treats a refusal as an application error.
pub async fn post_ok(path: &str, params: Params) -> laravel::Result<Value> {
    post(path, params, None).await?.map_err(refused)
}

pub async fn get_ok(path: &str, query: Params) -> laravel::Result<Value> {
    get(path, query).await?.map_err(refused)
}

fn read(response: client::Response) -> laravel::Result<Result<Value, StripeError>> {
    let status = response.status().as_u16();
    let body: Value = response.json().unwrap_or(Value::Null);

    if (200..300).contains(&status) {
        return Ok(Ok(body));
    }

    Ok(Err(StripeError {
        status,
        message: body["error"]["message"]
            .as_str()
            .unwrap_or("Stripe refused the request.")
            .to_owned(),
        body,
    }))
}

fn refused(error: StripeError) -> laravel::Error {
    laravel::abort_with(502, format!("Stripe refused the request: {}", error.message))
}

fn secret() -> laravel::Result<String> {
    let key = laravel::config().section::<StripeConfig>().secret_key.clone();

    if key.is_empty() {
        return Err(laravel::abort_with(503, "Online payments aren't set up yet."));
    }

    Ok(key)
}
