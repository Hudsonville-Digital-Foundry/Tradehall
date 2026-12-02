use app::models::Client;
use app::testing::{contact_of, owner, staff_with};
use laravel::model::create;
use laravel::numeric::Decimal;
use laravel::testing::prelude::*;
use tradehall_core::billing;
use tradehall_invoicing::billing as invoicing;
use tradehall_invoicing::models::Invoice;
use tradehall_projects::models::{Milestone, Project, Task, TaskStatus};

#[laravel::test]
async fn staff_create_a_project_for_a_client(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;
    let client_id = client.id.to_string();

    app.post("/projects")
        .acting_as(&user)
        .form([
            ("client_id", client_id.as_str()),
            ("name", "Office network refresh"),
            ("description", ""),
            ("due_on", ""),
        ])
        .await
        .assert_redirect();

    let project = Project::first_where(Project::client_id.eq(client.id))
        .await?
        .expect("a project");
    assert_eq!(project.name, "Office network refresh");
    assert_eq!(project.due_on, None);

    Ok(())
}

#[laravel::test]
async fn viewers_see_projects_but_cannot_change_them(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["projects.projects.view"]).await?;
    let project = project().await?;

    app.get("/projects").acting_as(&user).await.assert_ok();
    app.get(format!("/projects/{}", project.id))
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("can_manage", json!(false));
    app.post(format!("/projects/{}/tasks", project.id))
        .acting_as(&user)
        .form([("title", "Run cable")])
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn tasks_move_across_the_board(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let project = project().await?;

    app.post(format!("/projects/{}/tasks", project.id))
        .acting_as(&user)
        .form([("title", "Run cable"), ("assignee_id", ""), ("due_on", "")])
        .await
        .assert_redirect();

    let task = Task::first_where(Task::project_id.eq(project.id))
        .await?
        .expect("a task");
    assert_eq!(task.status, TaskStatus::Todo);
    assert!(task.visible_to_client);

    app.patch(format!("/tasks/{}", task.id))
        .acting_as(&user)
        .form([("status", "done")])
        .await
        .assert_redirect();

    assert_eq!(Task::find_or_fail(task.id).await?.status, TaskStatus::Done);

    Ok(())
}

#[laravel::test]
async fn completing_a_milestone_sends_its_fee_to_billing(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let project = project().await?;
    let milestone = milestone(&project, "1500.00").await?;

    app.post(format!("/milestones/{}/completion", milestone.id))
        .acting_as(&user)
        .await
        .assert_redirect();

    let milestone = Milestone::find_or_fail(milestone.id).await?;
    assert!(milestone.completed_at.is_some());

    let unbilled = billing::unbilled(project.client_id).await?;
    assert_eq!(unbilled.len(), 1);
    assert_eq!(unbilled[0].source, "projects");
    assert_eq!(unbilled[0].amount(), decimal("1500.00"));
    assert_eq!(milestone.billable_item_id, Some(unbilled[0].id));

    app.post(format!("/milestones/{}/completion", milestone.id))
        .acting_as(&user)
        .await
        .assert_redirect();
    assert_eq!(billing::unbilled(project.client_id).await?.len(), 1);

    Ok(())
}

#[laravel::test]
async fn paying_the_invoice_marks_the_milestone_paid(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let project = project().await?;
    let mut milestone = milestone(&project, "800.00").await?;
    tradehall_projects::delivery::complete_milestone(&mut milestone, &user).await?;

    let mut invoice: Invoice = invoicing::invoice_unbilled(project.client_id, laravel::now().date())
        .await?
        .expect("an invoice");
    assert!(Milestone::find_or_fail(milestone.id).await?.paid_at.is_none());

    invoicing::mark_paid(&mut invoice).await?;

    assert!(Milestone::find_or_fail(milestone.id).await?.paid_at.is_some());
    let _ = app;

    Ok(())
}

#[laravel::test]
async fn contacts_see_their_projects_without_internal_tasks(app: Application) -> laravel::Result<()> {
    let project = project().await?;
    let client = Client::find_or_fail(project.client_id).await?;
    let contact = contact_of(&client).await?;
    create!(Task {
        project_id: project.id,
        title: "Order switches",
    })
    .await?;
    create!(Task {
        project_id: project.id,
        title: "Check margins",
        visible_to_client: false,
    })
    .await?;

    app.get("/portal/projects")
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("projects", 1);
    app.get(format!("/portal/projects/{}", project.id))
        .acting_as(&contact)
        .await
        .assert_inertia()
        .has_count("tasks", 1);

    let stranger = contact_of(&Client::factory().create().await?).await?;
    app.get(format!("/portal/projects/{}", project.id))
        .acting_as(&stranger)
        .await
        .assert_not_found();

    Ok(())
}

async fn project() -> laravel::Result<Project> {
    let client = Client::factory().create().await?;

    create!(Project {
        client_id: client.id,
        name: "Office network refresh",
    })
    .await
}

async fn milestone(project: &Project, amount: &str) -> laravel::Result<Milestone> {
    create!(Milestone {
        project_id: project.id,
        name: "Switches installed",
        amount: decimal(amount),
    })
    .await
}

fn decimal(value: &str) -> Decimal {
    value.parse().expect("a valid decimal")
}
