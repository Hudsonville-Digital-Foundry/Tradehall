use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use tradehall_core::access::{self, BRANDING};
use tradehall_core::branding::{self, DEFAULT_COLOR};

use crate::models::User;

#[laravel::input]
#[validate(authenticated)]
pub struct BrandingForm {
    #[validate(max_length(100))]
    name: Option<String>,
    #[validate(hex_color)]
    color: Option<String>,
    #[validate(email, max_length(255))]
    support_email: Option<String>,
    #[validate(max_length(50))]
    support_phone: Option<String>,
    #[validate(max_length(1000))]
    portal_welcome: Option<String>,
    #[serde(default)]
    hide_powered_by: bool,
}

pub async fn edit(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, BRANDING).await?;

    Ok(inertia::render(
        "Settings/Branding",
        props! {
            profile => branding::profile().await?,
            default_name => laravel::config().app.name.clone(),
            default_color => DEFAULT_COLOR,
        },
    ))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    Valid(form): Valid<BrandingForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, BRANDING).await?;

    let mut profile = branding::profile().await?;
    profile.name = form.name.unwrap_or_default().trim().to_owned();
    profile.color = form.color.map(|color| color.to_lowercase());
    profile.support_email = form.support_email;
    profile.support_phone = form.support_phone;
    profile.portal_welcome = form.portal_welcome;
    profile.hide_powered_by = form.hide_powered_by;

    branding::save(&profile).await?;

    inertia::flash("toast", "Branding saved.")?;

    Ok(redirect!(edit))
}
