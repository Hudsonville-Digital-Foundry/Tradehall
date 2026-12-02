use app::models::{Client, Role, User};
use app::testing::{contact_of, owner, staff_with};
use laravel::http::client::{self, Request};
use laravel::model::create;
use laravel::testing::prelude::*;
use serde_json::Value;
use tradehall_agents::models::{ActionStatus, Agent, AgentAction, AgentRun, AgentTool, RunStatus};
use tradehall_support::models::{Priority, Ticket, TicketReply};

const CLAUDE: &str = "api.anthropic.com/*";

fn tool_use(calls: &[(&str, Value)]) -> Value {
    let content: Vec<Value> = calls
        .iter()
        .enumerate()
        .map(|(index, (name, input))| json!({ "type": "tool_use", "id": format!("toolu_{index}"), "name": name, "input": input }))
        .collect();

    json!({
        "id": "msg_1",
        "type": "message",
        "role": "assistant",
        "model": "claude-opus-5-5",
        "content": content,
        "stop_reason": "tool_use",
        "usage": { "input_tokens": 900, "output_tokens": 120 }
    })
}

fn finished(text: &str) -> Value {
    json!({
        "id": "msg_2",
        "type": "message",
        "role": "assistant",
        "model": "claude-opus-5-5",
        "content": [{ "type": "text", "text": text }],
        "stop_reason": "end_turn",
        "usage": { "input_tokens": 1200, "output_tokens": 80 }
    })
}

fn messages(request: &Request) -> Vec<Value> {
    request.data()["messages"].as_array().cloned().unwrap_or_default()
}

/// The first number after `"key":` in the opening message, such as the ticket ID a signal sends.
fn id_in_task(request: &Request, key: &str) -> i64 {
    let task = messages(request)[0]["content"].as_str().unwrap_or_default().to_owned();
    let start = task.find(&format!("\"{key}\":")).expect("the key") + key.len() + 3;

    task[start..]
        .chars()
        .take_while(char::is_ascii_digit)
        .collect::<String>()
        .parse()
        .expect("a number")
}

async fn agent_with(
    role_permissions: &[&str],
    tools: &[(&str, bool)],
    signals: &[&str],
    intake: bool,
) -> laravel::Result<Agent> {
    let account = staff_with(role_permissions).await?;
    let tools = laravel::db::Json(
        tools
            .iter()
            .map(|(name, approval)| AgentTool {
                name: (*name).to_owned(),
                approval: *approval,
            })
            .collect::<Vec<_>>(),
    );
    let signals = laravel::db::Json(signals.iter().map(|key| (*key).to_owned()).collect::<Vec<_>>());

    create!(Agent {
        name: "Support triage",
        user_id: account.id,
        model: "claude-opus-5-5",
        effort: "medium",
        instructions: "Triage tickets.",
        tools,
        signals,
        intake_key: intake.then(|| "intake-key-123".to_owned()),
        active: true,
    })
    .await
}

#[laravel::test]
async fn a_new_ticket_starts_triage_and_holds_the_reply_for_approval(app: Application) -> laravel::Result<()> {
    let agent = agent_with(
        &["support.tickets.view", "support.tickets.manage", "clients.view"],
        &[
            ("support_get_ticket", false),
            ("support_update_ticket", false),
            ("support_reply", true),
        ],
        &["support.ticket_opened"],
        false,
    )
    .await?;
    let client = Client::factory().create().await?;
    let contact = contact_of(&client).await?;

    let http = client::fake().with(CLAUDE, |request: &Request| {
        if messages(request).len() > 1 {
            return finished("Set priority to high and drafted a reply for approval.");
        }

        let ticket_id = id_in_task(request, "ticket_id");

        tool_use(&[
            ("support_get_ticket", json!({ "ticket_id": ticket_id })),
            (
                "support_update_ticket",
                json!({ "ticket_id": ticket_id, "priority": "high" }),
            ),
            (
                "support_reply",
                json!({ "ticket_id": ticket_id, "body": "We're on it. Can you send a photo of the error?" }),
            ),
        ])
    });

    app.post("/portal/tickets")
        .acting_as(&contact)
        .form([
            ("subject", "Can't print"),
            ("body", "The office printer shows an error."),
            ("priority", "normal"),
        ])
        .await
        .assert_redirect();

    let ticket = Ticket::first_where(Ticket::client_id.eq(client.id))
        .await?
        .expect("a ticket");
    let run = AgentRun::first_where(AgentRun::agent_id.eq(agent.id))
        .await?
        .expect("a run");

    assert_eq!(run.status, RunStatus::Completed);
    assert_eq!(
        run.output.as_deref(),
        Some("Set priority to high and drafted a reply for approval.")
    );
    assert_eq!(run.signal_key.as_deref(), Some("support.ticket_opened"));
    assert_eq!(run.input_tokens, 2100);
    assert_eq!(Ticket::find_or_fail(ticket.id).await?.priority, Priority::High);

    http.assert_sent(|request| {
        request.has_header("anthropic-version", "2026-10-21")
            && request.has_header("x-api-key", "sk-ant-test")
            && request.data()["model"] == "claude-opus-5-5"
            && request.data()["fallbacks"] == "default"
            && request.data()["tools"].as_array().map_or(0, Vec::len) == 3
    });
    http.assert_sent(|request| {
        let sent = messages(request);

        sent.len() == 3 && sent[2]["content"].as_array().map_or(0, Vec::len) == 3
    });

    let replies = || {
        TicketReply::query()
            .filter(TicketReply::ticket_id.eq(ticket.id))
            .count()
    };
    assert_eq!(replies().await?, 1);

    let action = AgentAction::first_where(AgentAction::agent_run_id.eq(run.id))
        .await?
        .expect("an action");
    assert_eq!(action.tool, "support_reply");
    assert_eq!(action.status, ActionStatus::Pending);

    let staff = owner().await?;

    app.post(format!("/agents/actions/{}/decision", action.id))
        .acting_as(&staff)
        .from("/agents")
        .json(json!({ "approve": true }))
        .await
        .assert_redirect();

    assert_eq!(AgentAction::find_or_fail(action.id).await?.status, ActionStatus::Done);
    app.assert_database_has(
        "ticket_replies",
        json!({ "ticket_id": ticket.id, "user_id": agent.user_id, "internal": false }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn an_agent_only_gets_tools_its_role_permits(app: Application) -> laravel::Result<()> {
    let agent = agent_with(
        &["support.tickets.view"],
        &[("support_get_ticket", false), ("support_reply", false)],
        &[],
        false,
    )
    .await?;
    let staff = owner().await?;

    let http = client::fake().with(CLAUDE, |request: &Request| {
        if messages(request).len() > 1 {
            return finished("I couldn't reply.");
        }

        tool_use(&[("support_reply", json!({ "ticket_id": 1, "body": "Hi" }))])
    });

    app.post(format!("/agents/{}/runs", agent.id))
        .acting_as(&staff)
        .form([("input", "Reply to ticket 1.")])
        .await
        .assert_redirect();

    http.assert_sent(|request| {
        request.data()["tools"]
            .as_array()
            .is_some_and(|tools| tools.len() == 1 && tools[0]["name"] == "support_get_ticket")
    });
    http.assert_sent(|request| {
        messages(request)
            .get(2)
            .is_some_and(|reply| reply["content"][0]["is_error"] == true)
    });
    app.assert_database_count("ticket_replies", 0).await;

    Ok(())
}

#[laravel::test]
async fn the_intake_form_adds_the_client_and_opens_a_ticket(app: Application) -> laravel::Result<()> {
    let agent = agent_with(
        &["clients.view", "clients.manage", "support.tickets.manage"],
        &[("clients_create", false), ("support_open_ticket", false)],
        &[],
        true,
    )
    .await?;

    let _http = client::fake().with(CLAUDE, |request: &Request| {
        let sent = messages(request);

        match sent.len() {
            1 => tool_use(&[(
                "clients_create",
                json!({ "name": "Harbor Dental", "email": "office@harbordental.test" }),
            )]),
            3 => {
                let result: Value = serde_json::from_str(sent[2]["content"][0]["content"].as_str().unwrap_or("{}"))
                    .unwrap_or(Value::Null);

                tool_use(&[(
                    "support_open_ticket",
                    json!({
                        "client_id": result["client"]["id"],
                        "subject": "Wi-Fi for a new office",
                        "body": "Harbor Dental wants Wi-Fi set up in their new office.",
                        "priority": "normal",
                    }),
                )])
            }
            _ => finished("Added Harbor Dental and opened a ticket."),
        }
    });

    app.post("/intake/intake-key-123")
        .json(json!({ "name": "Dana", "email": "office@harbordental.test", "company": "Harbor Dental", "message": "We need Wi-Fi in our new office." }))
        .await
        .assert_status(202);

    let client = Client::first_where(Client::name.eq("Harbor Dental"))
        .await?
        .expect("a client");
    let ticket = Ticket::first_where(Ticket::client_id.eq(client.id))
        .await?
        .expect("a ticket");

    assert_eq!(ticket.user_id, agent.user_id);
    app.assert_database_count("agent_runs", 1).await;

    app.post("/intake/intake-key-123")
        .json(json!({ "name": "Dana", "message": "No way to reach me." }))
        .await
        .assert_status(422);
    app.post("/intake/wrong-key")
        .json(json!({ "email": "a@b.test", "message": "Hi" }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn a_failed_api_call_fails_the_run(app: Application) -> laravel::Result<()> {
    let agent = agent_with(&["support.tickets.view"], &[], &[], false).await?;
    let staff = owner().await?;
    let _http = client::fake().with(
        CLAUDE,
        client::response()
            .status(529)
            .body(r#"{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}"#),
    );

    app.post(format!("/agents/{}/runs", agent.id))
        .acting_as(&staff)
        .form([("input", "Anything overdue?")])
        .await
        .assert_redirect();

    let run = AgentRun::first_where(AgentRun::agent_id.eq(agent.id))
        .await?
        .expect("a run");
    assert_eq!(run.status, RunStatus::Failed);
    assert!(run.error.as_deref().is_some_and(|error| error.contains("Overloaded")));

    Ok(())
}

#[laravel::test]
async fn staff_set_up_agents_with_their_own_account(app: Application) -> laravel::Result<()> {
    let staff = owner().await?;
    let role = create!(Role { name: "Agent: support" }).await?;

    app.post("/agents")
        .acting_as(&staff)
        .from("/agents/create")
        .json(json!({
            "name": "Triage",
            "role_id": role.id,
            "model": "claude-opus-5-5",
            "effort": "medium",
            "instructions": "Triage tickets.",
            "tools": [{ "name": "support_get_ticket", "approval": true }, { "name": "support_reply", "approval": true }],
            "signals": ["support.ticket_opened"],
            "intake": true,
            "active": true,
        }))
        .await
        .assert_redirect();

    let agent = Agent::first_where(Agent::name.eq("Triage")).await?.expect("an agent");
    let account = User::find_or_fail(agent.user_id).await?;

    assert_eq!(account.role_id, Some(role.id));
    assert!(account.is_staff());
    assert!(agent.intake_key.is_some());
    assert!(!agent.tool("support_get_ticket").expect("a tool").approval);
    assert!(agent.tool("support_reply").expect("a tool").approval);

    app.post("/agents")
        .acting_as(&staff)
        .from("/agents/create")
        .json(json!({
            "name": "Bad",
            "role_id": role.id,
            "model": "claude-opus-5-5",
            "effort": "medium",
            "instructions": "x",
            "tools": [{ "name": "no_such_tool" }],
        }))
        .await
        .assert_status(422)
        .assert_json_path(
            "errors.tools.0",
            "One of the tools isn't offered by an installed module.",
        );

    let technician = staff_with(&["support.tickets.view"]).await?;
    app.get("/agents").acting_as(&technician).await.assert_forbidden();

    Ok(())
}
