use app::models::User;
use app::testing::owner;
use laravel::cache;
use laravel::testing::prelude::*;

const PASSWORD: &str = "a-long-Owner-passw0rd!";

async fn setup_token(app: &Application) -> laravel::Result<String> {
    app.get("/setup")
        .await
        .assert_ok()
        .assert_inertia()
        .component("Auth/Setup");

    Ok(cache::get::<String>("setup:token").await?.expect("a setup token"))
}

fn owner_form(token: &str) -> [(&str, &str); 5] {
    [
        ("token", token),
        ("name", "Olivia Owner"),
        ("email", "Olivia@Example.com"),
        ("password", PASSWORD),
        ("password_confirmation", PASSWORD),
    ]
}

#[laravel::test]
async fn a_fresh_install_sends_visitors_to_setup(app: Application) {
    app.get("/login").await.assert_redirect_to("/setup");
}

#[laravel::test]
async fn setup_creates_an_owner_who_can_do_everything(app: Application) -> laravel::Result<()> {
    let token = setup_token(&app).await?;

    app.post("/setup")
        .form(owner_form(&token))
        .await
        .assert_redirect_to("/");

    let user = User::query()
        .filter(User::email.eq("olivia@example.com"))
        .first()
        .await?
        .expect("the owner");
    assert!(user.is_staff());
    assert!(user.can("anything.at.all").await?);

    app.get("/login")
        .await
        .assert_ok()
        .assert_inertia()
        .component("Auth/Login");

    Ok(())
}

#[laravel::test]
async fn setup_needs_the_token_from_the_log(app: Application) -> laravel::Result<()> {
    setup_token(&app).await?;

    app.post("/setup")
        .from("/setup")
        .form(owner_form("guessed"))
        .await
        .assert_redirect_back_with_errors(&["token"]);

    assert!(!User::query().exists().await?);

    Ok(())
}

#[laravel::test]
async fn setup_closes_once_an_account_exists(app: Application) -> laravel::Result<()> {
    owner().await?;

    app.get("/setup").await.assert_redirect_to("/login");
    app.post("/setup")
        .form(owner_form("anything"))
        .await
        .assert_redirect_to("/login");

    assert_eq!(User::query().count().await?, 1);

    Ok(())
}
