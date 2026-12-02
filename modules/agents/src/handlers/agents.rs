use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str;
use serde_json::json;
use tradehall_core::models::{Role, User};
use tradehall_core::{Effect, Registry, access};

use crate::models::{ActionStatus, Agent, AgentAction, AgentRun, AgentTool};
use crate::{PERMISSION, claude, presets};

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, PERMISSION).await?;

    let agents = Agent::query().order_by(Agent::name).get().await?;
    let pending = AgentAction::query()
        .with(AgentAction::agent)
        .filter(AgentAction::status.eq(ActionStatus::Pending))
        .order_by(AgentAction::id)
        .get()
        .await?;
    let runs = AgentRun::query()
        .with(AgentRun::agent)
        .order_by(AgentRun::id.desc())
        .limit(20)
        .get()
        .await?;

    Ok(inertia::render(
        "Agents/Index",
        props! {
            agents,
            pending,
            runs,
            configured => claude::configured(),
        },
    ))
}

pub async fn create(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    access::authorize(&user, PERMISSION).await?;

    form_page(None).await
}

pub async fn edit(Authenticated(user): Authenticated<User>, agent: Agent) -> laravel::Result<Page> {
    access::authorize(&user, PERMISSION).await?;

    form_page(Some(agent)).await
}

async fn form_page(agent: Option<Agent>) -> laravel::Result<Page> {
    let registry = laravel::resolve::<Registry>().await?;
    let tools: Vec<_> = registry.tools().iter().map(|tool| tool.summary()).collect();
    let roles = Role::query().order_by(Role::name).get().await?;
    let role_id = match &agent {
        Some(agent) => User::find(agent.user_id).await?.and_then(|account| account.role_id),
        None => None,
    };

    Ok(inertia::render(
        "Agents/Form",
        props! {
            agent,
            role_id,
            roles,
            tools,
            signals => registry.signals(),
            presets => presets::all(),
            models => claude::MODELS,
            efforts => claude::EFFORTS,
        },
    ))
}

#[laravel::input]
#[validate(authenticated)]
pub struct AgentForm {
    #[validate(required, max_length(100))]
    pub name: String,
    #[validate(max_length(500))]
    pub description: Option<String>,
    #[validate(required)]
    pub role_id: i64,
    #[validate(required)]
    pub model: String,
    #[validate(required)]
    pub effort: String,
    #[validate(required, max_length(20000))]
    pub instructions: String,
    #[serde(default)]
    pub tools: Vec<ToolChoice>,
    #[serde(default)]
    pub signals: Vec<String>,
    #[serde(default)]
    pub intake: bool,
    #[serde(default)]
    pub active: bool,
}

#[laravel::input]
pub struct ToolChoice {
    #[validate(required)]
    pub name: String,
    #[serde(default)]
    pub approval: bool,
}

/// The tools as stored, after checking every name. Read-only tools never wait for approval.
async fn checked(form: &AgentForm) -> laravel::Result<Vec<AgentTool>> {
    let registry = laravel::resolve::<Registry>().await?;

    if !claude::MODELS.contains(&form.model.as_str()) {
        laravel::validation::invalid!(model => "Pick one of the listed models.");
    }

    if !claude::EFFORTS.contains(&form.effort.as_str()) {
        laravel::validation::invalid!(effort => "Pick low, medium, or high.");
    }

    if Role::find(form.role_id).await?.is_none() {
        laravel::validation::invalid!(role_id => "Pick a role.");
    }

    let known_signals = registry.signals();

    if form
        .signals
        .iter()
        .any(|key| !known_signals.iter().any(|signal| signal.key == key))
    {
        laravel::validation::invalid!(signals => "One of the signals isn't offered by an installed module.");
    }

    let mut tools = Vec::new();

    for choice in &form.tools {
        let Some(tool) = registry.tool(&choice.name) else {
            laravel::validation::invalid!(tools => "One of the tools isn't offered by an installed module.");
        };

        tools.push(AgentTool {
            name: choice.name.clone(),
            approval: choice.approval && tool.effect == Effect::Write,
        });
    }

    Ok(tools)
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(form): Valid<AgentForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, PERMISSION).await?;

    let tools = laravel::db::Json(checked(&form).await?);
    let signals = laravel::db::Json(form.signals.clone());

    let account = create!(User {
        name: form.name.clone(),
        email: format!("agent-{}@agents.tradehall.invalid", str::random(16).to_lowercase()),
        password: str::random(48),
        role_id: form.role_id,
    })
    .await?;

    let agent = create!(Agent {
        name: form.name,
        description: form.description,
        user_id: account.id,
        model: form.model,
        effort: form.effort,
        instructions: form.instructions,
        tools,
        signals,
        intake_key: form.intake.then(|| str::random(32)),
        active: form.active,
    })
    .await?;

    inertia::flash("toast", "Agent created.")?;

    Ok(Redirect::to(format!("/agents/{}", agent.id)))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    mut agent: Agent,
    Valid(form): Valid<AgentForm>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, PERMISSION).await?;

    let tools = laravel::db::Json(checked(&form).await?);
    let signals = laravel::db::Json(form.signals.clone());
    let intake_key = match (form.intake, agent.intake_key.clone()) {
        (true, Some(key)) => Some(key),
        (true, None) => Some(str::random(32)),
        (false, _) => None,
    };

    let mut account = User::find_or_fail(agent.user_id).await?;

    update!(account {
        name: form.name.clone(),
        role_id: form.role_id,
    })
    .await?;

    update!(agent {
        name: form.name,
        description: form.description,
        model: form.model,
        effort: form.effort,
        instructions: form.instructions,
        tools,
        signals,
        intake_key,
        active: form.active,
    })
    .await?;

    inertia::flash("toast", "Agent saved.")?;

    Ok(Redirect::to(format!("/agents/{}", agent.id)))
}

pub async fn show(Authenticated(user): Authenticated<User>, agent: Agent) -> laravel::Result<Page> {
    access::authorize(&user, PERMISSION).await?;

    let account = User::find_or_fail(agent.user_id).await?;
    let usable: Vec<&str> = crate::runner::tools_for(&agent, &account)
        .await?
        .iter()
        .map(|tool| tool.name)
        .collect();
    let registry = laravel::resolve::<Registry>().await?;
    let tools: Vec<_> = agent
        .tools
        .0
        .iter()
        .map(|setting| {
            let tool = registry.tool(&setting.name);

            json!({
                "name": setting.name,
                "title": tool.as_ref().map_or(setting.name.as_str(), |tool| tool.title),
                "effect": tool.as_ref().map(|tool| tool.effect),
                "approval": setting.approval,
                "allowed": usable.contains(&setting.name.as_str()),
            })
        })
        .collect();
    let runs = AgentRun::query()
        .filter(AgentRun::agent_id.eq(agent.id))
        .order_by(AgentRun::id.desc())
        .limit(25)
        .get()
        .await?;
    let role = match account.role_id {
        Some(role_id) => Role::find(role_id).await?.map(|role| role.name),
        None => None,
    };

    Ok(inertia::render(
        "Agents/Show",
        props! {
            intake_url => agent.intake_key.as_ref().map(|key| laravel::url::to(&format!("/intake/{key}"))),
            agent,
            role,
            tools,
            runs,
            configured => claude::configured(),
        },
    ))
}
