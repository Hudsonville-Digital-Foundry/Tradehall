use app::models::Client;
use app::testing::{owner, staff_with};
use laravel::model::create;
use laravel::testing::prelude::*;
use tradehall_core::{Registry, ToolError};
use tradehall_projects::models::{Project, Task, TaskStatus};

async fn registry() -> laravel::Result<Registry> {
    Ok((*laravel::resolve::<Registry>().await?).clone())
}

#[laravel::test]
async fn every_tool_has_a_unique_api_safe_name(_app: Application) -> laravel::Result<()> {
    let tools = registry().await?.tools();
    let mut names: Vec<&str> = tools.iter().map(|tool| tool.name).collect();

    assert_eq!(names.len(), 18);
    assert!(names.iter().all(|name| {
        name.len() <= 64
            && name
                .chars()
                .all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || c == '_')
    }));

    names.sort_unstable();
    names.dedup();
    assert_eq!(names.len(), tools.len());

    for tool in &tools {
        assert_eq!((tool.input_schema)()["type"], "object", "{}", tool.name);
    }

    Ok(())
}

#[laravel::test]
async fn clients_and_invoices_through_tools(_app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let registry = registry().await?;

    let added = registry
        .call(
            &user,
            "clients_create",
            json!({ "name": "Lakeview Vet", "email": "desk@lakeview.test" }),
        )
        .await
        .expect("a client");
    let client_id = added["client"]["id"].as_i64().expect("an id");

    let found = registry
        .call(&user, "clients_search", json!({ "query": "lakeview" }))
        .await
        .expect("results");
    assert_eq!(found["clients"][0]["id"], client_id);

    let issued = registry
        .call(
            &user,
            "invoicing_create_invoice",
            json!({
                "client_id": client_id,
                "lines": [
                    { "description": "Managed IT, 4 seats", "quantity": 4, "unit_price": "45.00" },
                    { "description": "Backup", "quantity": "1", "unit_price": 30 }
                ]
            }),
        )
        .await
        .expect("an invoice");
    assert_eq!(issued["invoice"]["total"], json!("210.00"));

    let summary = registry
        .call(&user, "invoicing_summary", json!({}))
        .await
        .expect("a summary");
    assert_eq!(summary["open_invoices"], 1);

    let paid = registry
        .call(
            &user,
            "invoicing_record_payment",
            json!({ "invoice_id": issued["invoice"]["id"] }),
        )
        .await
        .expect("paid");
    assert_eq!(paid["invoice"]["status"], "paid");

    let again = registry
        .call(
            &user,
            "invoicing_record_payment",
            json!({ "invoice_id": issued["invoice"]["id"] }),
        )
        .await;
    assert!(matches!(again, Err(ToolError::Failed(_))));

    let bad = registry
        .call(
            &user,
            "invoicing_create_invoice",
            json!({ "client_id": client_id, "lines": [{ "description": "x", "quantity": "lots", "unit_price": 1 }] }),
        )
        .await;
    assert!(matches!(bad, Err(ToolError::InvalidInput(_))));

    Ok(())
}

#[laravel::test]
async fn time_and_project_tasks_through_tools(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let registry = registry().await?;
    let client = Client::factory().create().await?;
    let project = create!(Project {
        client_id: client.id,
        name: "Office move",
    })
    .await?;

    registry
        .call(
            &user,
            "timesheets_log_time",
            json!({ "client_id": client.id, "hours": 1.5, "description": "Moved the switch" }),
        )
        .await
        .expect("an entry");
    app.assert_database_has(
        "billable_items",
        json!({ "client_id": client.id, "source": "timesheets" }),
    )
    .await;

    let added = registry
        .call(
            &user,
            "projects_add_task",
            json!({ "project_id": project.id, "title": "Label cables", "internal": true }),
        )
        .await
        .expect("a task");
    let task_id = added["task"]["id"].as_i64().expect("an id");

    registry
        .call(
            &user,
            "projects_move_task",
            json!({ "task_id": task_id, "status": "done" }),
        )
        .await
        .expect("moved");

    let task = Task::find_or_fail(task_id).await?;
    assert_eq!(task.status, TaskStatus::Done);
    assert!(!task.visible_to_client);

    Ok(())
}

#[laravel::test]
async fn tools_check_permissions_and_refuse_contacts(_app: Application) -> laravel::Result<()> {
    let registry = registry().await?;
    let viewer = staff_with(&["invoicing.invoices.view"]).await?;
    let client = Client::factory().create().await?;
    let contact = app::testing::contact_of(&client).await?;

    let denied = registry
        .call(
            &viewer,
            "invoicing_create_invoice",
            json!({ "client_id": client.id, "lines": [] }),
        )
        .await;
    assert!(matches!(denied, Err(ToolError::Denied(_))));

    assert!(registry.tools_for(&contact).await?.is_empty());
    let refused = registry.call(&contact, "invoicing_list_invoices", json!({})).await;
    assert!(matches!(refused, Err(ToolError::Denied(_))));

    let names: Vec<&str> = registry
        .tools_for(&viewer)
        .await?
        .iter()
        .map(|tool| tool.name)
        .collect();
    assert_eq!(
        names,
        ["invoicing_list_invoices", "invoicing_get_invoice", "invoicing_summary"]
    );

    Ok(())
}
