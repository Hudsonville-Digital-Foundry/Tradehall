use laravel::db::seeder;
use laravel::model::create;
use laravel::numeric::Decimal;
use laravel::prelude::*;
use tradehall_agents::models::{Agent, AgentTool};
use tradehall_agents::presets;
use tradehall_core::billing::{self, NewItem};
use tradehall_invoicing::billing::{self as invoicing, Draft, Line};
use tradehall_invoicing::models::Interval;
use tradehall_invoicing::recurring::{self, Plan, PlanLine};
use tradehall_projects::delivery;
use tradehall_projects::models::{Milestone, Project, Task, TaskStatus};
use tradehall_support::conversation;
use tradehall_support::models::Priority;

use crate::models::{Client, Role, RolePermission, User};

/// Demo data: an owner, a technician, three clients with portal contacts, and some work.
#[seeder(default)]
pub async fn database() -> laravel::Result<()> {
    let owner_role = role("Owner", &["*"]).await?;
    let technician_role = role(
        "Technician",
        &[
            "clients.view",
            "support.tickets.view",
            "support.tickets.manage",
            "timesheets.time.log",
            "invoicing.invoices.view",
            "projects.projects.view",
            "projects.projects.manage",
        ],
    )
    .await?;

    let owner = create!(User::factory() {
        name: "Olivia Owner",
        email: "owner@tradehall.test",
        role_id: owner_role.id,
    })
    .await?;

    let technician = create!(User::factory() {
        name: "Theo Technician",
        email: "tech@tradehall.test",
        role_id: technician_role.id,
    })
    .await?;

    let agency = create!(Client {
        name: "Lakeshore Insurance Agency",
        email: "office@lakeshore.test",
        phone: "616-555-0142",
    })
    .await?;

    let bakery = create!(Client {
        name: "Main Street Bakery",
        email: "hello@mainstreetbakery.test"
    })
    .await?;
    create!(Client {
        name: "Riverbend CPA",
        email: "front@riverbend.test"
    })
    .await?;

    let contact = create!(User::factory() {
        name: "Carla Contact",
        email: "client@tradehall.test",
        client_id: agency.id,
    })
    .await?;

    let today = laravel::now().date();

    invoicing::issue(Draft {
        client_id: agency.id,
        issued_on: today.checked_sub(20.days())?,
        due_on: today.checked_add(10.days())?,
        notes: Some("Monthly managed IT plan.".to_owned()),
        lines: vec![
            Line {
                description: "Managed IT, 8 workstations".to_owned(),
                quantity: decimal("8"),
                unit_price: decimal("45.00"),
                billable_item_id: None,
            },
            Line {
                description: "Network and Wi-Fi monitoring".to_owned(),
                quantity: decimal("1"),
                unit_price: decimal("60.00"),
                billable_item_id: None,
            },
        ],
    })
    .await?;

    billing::record(NewItem {
        client_id: agency.id,
        source: "timesheets",
        description: "Printer driver rollout".to_owned(),
        quantity: decimal("1.50"),
        unit_price: decimal("125.00"),
    })
    .await?;

    let mut ticket = conversation::open(
        agency.id,
        &contact,
        "Front desk printer jams every morning".to_owned(),
        "The printer at reception jams on the first job each day. Can someone take a look?".to_owned(),
        Priority::High,
    )
    .await?;

    conversation::reply(
        &mut ticket,
        &owner,
        "Thanks Carla. We'll stop by Thursday morning to check the rollers.".to_owned(),
        false,
    )
    .await?;

    conversation::open(
        bakery.id,
        &owner,
        "Set up the new point-of-sale tablet".to_owned(),
        "Opened on the bakery's behalf after their call.".to_owned(),
        Priority::Normal,
    )
    .await?;

    recurring::start(Plan {
        client_id: agency.id,
        interval: Interval::Monthly,
        starts_on: today.first_of_month().checked_add(1.month())?,
        ends_on: None,
        due_days: 15,
        notes: Some("Monthly managed IT plan.".to_owned()),
        lines: vec![PlanLine {
            description: "Managed IT, 8 workstations".to_owned(),
            quantity: decimal("8"),
            unit_price: decimal("45.00"),
        }],
    })
    .await?;

    let project = create!(Project {
        client_id: bakery.id,
        name: "Point-of-sale and Wi-Fi refresh",
        description: "Replace the old register with a tablet POS and split guest Wi-Fi from the shop network.",
        due_on: today.checked_add(21.days())?,
    })
    .await?;

    for (title, status, visible_to_client) in [
        ("Site survey", TaskStatus::Done, true),
        ("Order access points", TaskStatus::Done, true),
        ("Install access points", TaskStatus::Doing, true),
        ("Configure guest network", TaskStatus::Todo, true),
        ("Confirm margin on hardware quote", TaskStatus::Todo, false),
    ] {
        create!(Task {
            project_id: project.id,
            title,
            status,
            assignee_id: technician.id,
            visible_to_client,
        })
        .await?;
    }

    let mut survey = create!(Milestone {
        project_id: project.id,
        name: "Site survey and design",
        amount: decimal("350.00"),
    })
    .await?;
    delivery::complete_milestone(&mut survey, &owner).await?;

    create!(Milestone {
        project_id: project.id,
        name: "Network installed",
        amount: decimal("1200.00"),
        due_on: today.checked_add(14.days())?,
    })
    .await?;

    let agent_role = role(
        "Support agent",
        &[
            "clients.view",
            "clients.manage",
            "support.tickets.view",
            "support.tickets.manage",
            "invoicing.invoices.view",
            "projects.projects.view",
        ],
    )
    .await?;

    for key in ["support", "intake"] {
        agent_from_preset(key, &agent_role).await?;
    }

    Ok(())
}

/// Agents stay idle until ANTHROPIC_API_KEY is set.
async fn agent_from_preset(key: &str, role: &Role) -> laravel::Result<Agent> {
    let preset = presets::all()
        .into_iter()
        .find(|preset| preset.key == key)
        .expect("a preset");

    let account = create!(User::factory() {
        name: preset.name,
        email: format!("{key}-agent@agents.tradehall.invalid"),
        password: laravel::str::random(48),
        role_id: role.id,
    })
    .await?;

    let tools: Vec<AgentTool> = preset.tools;
    let tools = laravel::db::Json(tools);
    let signals = laravel::db::Json(preset.signals.iter().map(|key| (*key).to_owned()).collect::<Vec<_>>());

    create!(Agent {
        name: preset.name,
        description: preset.description,
        user_id: account.id,
        model: tradehall_agents::claude::DEFAULT_MODEL,
        effort: "medium",
        instructions: preset.instructions,
        tools,
        signals,
        intake_key: preset.intake.then(|| format!("demo-{key}")),
        active: true,
    })
    .await
}

async fn role(name: &str, permissions: &[&str]) -> laravel::Result<Role> {
    let role = create!(Role { name }).await?;

    for permission in permissions {
        create!(RolePermission {
            role_id: role.id,
            permission: *permission
        })
        .await?;
    }

    Ok(role)
}

fn decimal(value: &str) -> Decimal {
    value.parse().expect("a valid decimal")
}
