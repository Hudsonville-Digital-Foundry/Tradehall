use laravel::prelude::*;

use crate::StripeConfig;
use crate::webhook;

/// Receives Stripe's events. Stripe retries anything that isn't a 2xx, so a failure here is safe.
pub async fn store(request: Request) -> laravel::Result<&'static str> {
    let payload = request.content().or_abort(400)?;
    let signature = request.header("stripe-signature").or_abort(400)?;
    let secret = laravel::config().section::<StripeConfig>().webhook_secret.clone();

    if !webhook::verify(
        payload.as_ref(),
        signature,
        &secret,
        laravel::now().timestamp().as_second(),
    ) {
        return Err(laravel::abort(400));
    }

    let event: serde_json::Value = serde_json::from_slice(payload.as_ref()).map_err(|_| laravel::abort(400))?;

    webhook::handle(&event).await?;

    Ok("ok")
}
