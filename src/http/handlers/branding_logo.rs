use laravel::http::UploadedFile;
use laravel::inertia;
use laravel::prelude::*;
use tradehall_core::access::{self, BRANDING};

use crate::http::handlers::branding;
use crate::models::User;

/// SVG is refused: it can carry scripts, and the logo is served from this site's own origin.
#[laravel::input]
#[validate(authenticated)]
pub struct LogoForm {
    #[validate(required, image, max_kilobytes(512))]
    logo: UploadedFile,
}

/// Serves the logo to anyone, since the login page shows it.
pub async fn show() -> laravel::Result<Response> {
    let Some((content_type, bytes)) = tradehall_core::branding::logo().await? else {
        return Err(laravel::abort(404));
    };

    Ok(bytes.into_response().with_headers([
        ("content-type", content_type),
        ("cache-control", "public, max-age=31536000, immutable".to_owned()),
        ("x-content-type-options", "nosniff".to_owned()),
    ]))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(form): Valid<LogoForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, BRANDING).await?;

    let content_type = form.logo.content_type().unwrap_or("image/png").to_owned();
    let bytes = form.logo.bytes().await?;

    tradehall_core::branding::store_logo(&content_type, &bytes).await?;

    inertia::flash("toast", "Logo uploaded.")?;

    Ok(redirect!(branding::edit))
}

pub async fn destroy(Authenticated(user): Authenticated<User>) -> laravel::Result<Redirect> {
    access::authorize(&user, BRANDING).await?;

    tradehall_core::branding::remove_logo().await?;

    inertia::flash("toast", "Logo removed.")?;

    Ok(redirect!(branding::edit))
}
