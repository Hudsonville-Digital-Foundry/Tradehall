use app::models::Client;
use app::testing::{contact_of, owner, staff_with};
use laravel::testing::prelude::*;
use serde_json::Value;
use tradehall_mcp::{oauth, tokens};
use tradehall_support::models::{Priority, Ticket};

fn rpc(id: i64, method: &str, params: Value) -> Value {
    json!({ "jsonrpc": "2.0", "id": id, "method": method, "params": params })
}

#[laravel::test]
async fn the_endpoint_asks_for_oauth_without_a_token(app: Application) -> laravel::Result<()> {
    app.post("/mcp")
        .json(rpc(1, "initialize", json!({})))
        .await
        .assert_status(401)
        .assert_header_contains("www-authenticate", "/.well-known/oauth-protected-resource");

    app.get("/.well-known/oauth-protected-resource")
        .await
        .assert_ok()
        .assert_json_path("resource", oauth::resource().as_str());

    app.get("/.well-known/oauth-authorization-server")
        .await
        .assert_ok()
        .assert_json_path("code_challenge_methods_supported.0", "S256");

    Ok(())
}

#[laravel::test]
async fn a_personal_token_lists_only_the_tools_its_owner_may_use(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["mcp.connect", "support.tickets.view"]).await?;
    let token = tokens::personal(&user, "Claude Code".to_owned()).await?.access_token;

    app.post("/mcp")
        .token(&token)
        .json(rpc(
            1,
            "initialize",
            json!({ "protocolVersion": "2025-06-18", "capabilities": {} }),
        ))
        .await
        .assert_ok()
        .assert_json_path("result.protocolVersion", "2025-06-18")
        .assert_json_path("result.serverInfo.name", "tradehall");

    app.post("/mcp")
        .token(&token)
        .json(json!({ "jsonrpc": "2.0", "method": "notifications/initialized" }))
        .await
        .assert_status(202);

    let listed = app
        .post("/mcp")
        .token(&token)
        .json(rpc(2, "tools/list", json!({})))
        .await;
    let names: Vec<String> = listed.json()["result"]["tools"]
        .as_array()
        .expect("tools")
        .iter()
        .map(|tool| tool["name"].as_str().unwrap_or_default().to_owned())
        .collect();

    assert_eq!(names, ["support_list_tickets", "support_get_ticket"]);

    app.post("/mcp")
        .token(&token)
        .json(rpc(
            3,
            "tools/call",
            json!({ "name": "clients_search", "arguments": {} }),
        ))
        .await
        .assert_ok()
        .assert_json_path("result.isError", true);

    Ok(())
}

#[laravel::test]
async fn staff_without_the_permission_cannot_connect(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["support.tickets.view"]).await?;
    let token = tokens::personal(&user, "Claude".to_owned()).await?.access_token;

    app.post("/mcp")
        .token(&token)
        .json(rpc(1, "tools/list", json!({})))
        .await
        .assert_status(401);

    Ok(())
}

#[laravel::test]
async fn tools_act_as_the_connected_staff_member(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let token = tokens::personal(&user, "Claude".to_owned()).await?.access_token;
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let ticket = tradehall_support::conversation::open(
        client.id,
        &contact,
        "Printer offline".to_owned(),
        "It shows offline.".to_owned(),
        Priority::Normal,
    )
    .await?;

    app.post("/mcp")
        .token(&token)
        .json(rpc(
            1,
            "tools/call",
            json!({
                "name": "support_reply",
                "arguments": { "ticket_id": ticket.id, "body": "Power-cycle it and tell us what the screen says." }
            }),
        ))
        .await
        .assert_ok()
        .assert_json_path("result.isError", false);

    app.assert_database_has(
        "ticket_replies",
        json!({ "ticket_id": ticket.id, "user_id": user.id, "internal": false }),
    )
    .await;

    app.post("/mcp")
        .token(&token)
        .json(rpc(
            2,
            "tools/call",
            json!({ "name": "support_get_ticket", "arguments": { "ticket_id": 999_999 } }),
        ))
        .await
        .assert_ok()
        .assert_json_path("result.isError", true);

    app.post("/mcp")
        .token(&token)
        .json(rpc(3, "tools/call", json!({ "name": "no_such_tool", "arguments": {} })))
        .await
        .assert_ok()
        .assert_json_path("error.code", -32602);

    assert_eq!(
        Ticket::find_or_fail(ticket.id).await?.status,
        tradehall_support::models::Status::Waiting
    );

    Ok(())
}

#[laravel::test]
async fn claude_connects_through_oauth_and_refreshes(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let redirect_uri = "https://claude.ai/api/mcp/auth_callback";

    let registered = app
        .post("/oauth/register")
        .json(json!({ "client_name": "Claude", "redirect_uris": [redirect_uri] }))
        .await
        .assert_created()
        .json();
    let client_id = registered["client_id"].as_str().expect("a client id").to_owned();

    let verifier = "a-long-random-verifier-of-at-least-43-characters-1234567890";
    let challenge = oauth::pkce_challenge(verifier);
    let query = format!(
        "/oauth/authorize?response_type=code&client_id={client_id}&redirect_uri={}&state=xyz&code_challenge={challenge}&code_challenge_method=S256",
        form_encode(redirect_uri)
    );

    app.get(&query)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .equals("client_name", "Claude");

    let approved = app
        .post("/oauth/authorize")
        .acting_as(&user)
        .header("X-Inertia", "true")
        .json(json!({
            "client_id": client_id,
            "redirect_uri": redirect_uri,
            "state": "xyz",
            "code_challenge": challenge,
            "approve": true,
        }))
        .await;
    approved.assert_status(409);
    let location = approved.header("x-inertia-location").expect("a location").to_owned();

    assert!(location.starts_with(&format!("{redirect_uri}?code=")));
    assert!(location.ends_with("&state=xyz"));

    let code = location
        .split("code=")
        .nth(1)
        .and_then(|rest| rest.split('&').next())
        .expect("a code")
        .to_owned();

    let exchange = |verifier: &str| {
        format!(
            "grant_type=authorization_code&code={code}&client_id={client_id}&redirect_uri={}&code_verifier={verifier}",
            form_encode(redirect_uri)
        )
    };

    app.post("/oauth/token")
        .header("content-type", "application/x-www-form-urlencoded")
        .body(exchange("the-wrong-verifier"))
        .await
        .assert_status(400)
        .assert_json_path("error", "invalid_grant");

    // A failed attempt burns the code, so a stolen code can't be retried.
    app.post("/oauth/token")
        .header("content-type", "application/x-www-form-urlencoded")
        .body(exchange(verifier))
        .await
        .assert_status(400);

    let code = approve(&app, &user, &client_id, redirect_uri, &challenge).await;
    let issued = app
        .post("/oauth/token")
        .header("content-type", "application/x-www-form-urlencoded")
        .body(format!(
            "grant_type=authorization_code&code={code}&client_id={client_id}&redirect_uri={}&code_verifier={verifier}",
            form_encode(redirect_uri)
        ))
        .await
        .assert_ok()
        .json();

    let access_token = issued["access_token"].as_str().expect("an access token").to_owned();
    let refresh_token = issued["refresh_token"].as_str().expect("a refresh token").to_owned();

    app.post("/mcp")
        .token(&access_token)
        .json(rpc(1, "tools/list", json!({})))
        .await
        .assert_ok();

    let refreshed = app
        .post("/oauth/token")
        .header("content-type", "application/x-www-form-urlencoded")
        .body(format!(
            "grant_type=refresh_token&refresh_token={refresh_token}&client_id={client_id}"
        ))
        .await
        .assert_ok()
        .json();

    assert_ne!(refreshed["access_token"], issued["access_token"]);

    app.post("/mcp")
        .token(&access_token)
        .json(rpc(2, "tools/list", json!({})))
        .await
        .assert_status(401);

    app.post("/oauth/token")
        .header("content-type", "application/x-www-form-urlencoded")
        .body(format!(
            "grant_type=refresh_token&refresh_token={refresh_token}&client_id={client_id}"
        ))
        .await
        .assert_status(400);

    Ok(())
}

#[laravel::test]
async fn unknown_redirects_and_client_contacts_are_refused(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;
    let user = owner().await?;
    let registered = app
        .post("/oauth/register")
        .json(json!({ "client_name": "Claude", "redirect_uris": ["https://claude.ai/api/mcp/auth_callback"] }))
        .await
        .json();
    let client_id = registered["client_id"].as_str().expect("a client id").to_owned();
    let challenge = oauth::pkce_challenge("verifier-verifier-verifier-verifier-verifier");

    app.get(format!(
        "/oauth/authorize?response_type=code&client_id={client_id}&redirect_uri=https%3A%2F%2Fevil.example%2Fcb&code_challenge={challenge}&code_challenge_method=S256"
    ))
    .acting_as(&user)
    .await
    .assert_ok()
    .assert_inertia()
    .has("problem");

    app.get(format!(
        "/oauth/authorize?response_type=code&client_id={client_id}&redirect_uri=https%3A%2F%2Fclaude.ai%2Fapi%2Fmcp%2Fauth_callback&code_challenge={challenge}&code_challenge_method=S256"
    ))
    .acting_as(&contact)
    .await
    .assert_ok()
    .assert_inertia()
    .has("problem");

    app.post("/oauth/register")
        .json(json!({ "client_name": "Sketchy", "redirect_uris": ["http://evil.example/cb"] }))
        .await
        .assert_status(400);

    Ok(())
}

async fn approve(
    app: &Application,
    user: &app::models::User,
    client_id: &str,
    redirect_uri: &str,
    challenge: &str,
) -> String {
    let approved = app
        .post("/oauth/authorize")
        .acting_as(user)
        .header("X-Inertia", "true")
        .json(json!({
            "client_id": client_id,
            "redirect_uri": redirect_uri,
            "code_challenge": challenge,
            "approve": true,
        }))
        .await;

    approved
        .header("x-inertia-location")
        .and_then(|location| location.split("code=").nth(1))
        .and_then(|rest| rest.split('&').next())
        .expect("a code")
        .to_owned()
}

fn form_encode(value: &str) -> String {
    value.replace(':', "%3A").replace('/', "%2F")
}

fn app_behind_a_proxy() -> Application {
    app::testing::configure()
        .with_env("TRUSTED_PROXIES", "10.0.0.0/8")
        .create()
}

#[laravel::test(app = app_behind_a_proxy)]
async fn oauth_metadata_uses_the_scheme_and_host_a_trusted_proxy_forwards(app: Application) -> laravel::Result<()> {
    app.get("/.well-known/oauth-protected-resource")
        .with_ip([10, 42, 0, 7])
        .header("x-forwarded-proto", "https")
        .header("x-forwarded-host", "tradehall.example.com")
        .await
        .assert_ok()
        .assert_json_path("resource", "https://tradehall.example.com/mcp");

    app.get("/.well-known/oauth-protected-resource")
        .with_ip([203, 0, 113, 7])
        .header("x-forwarded-proto", "https")
        .header("x-forwarded-host", "tradehall.example.com")
        .await
        .assert_ok()
        .assert_json_path("resource", oauth::resource().as_str());

    Ok(())
}
