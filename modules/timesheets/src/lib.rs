//! Timesheets: a sample module that logs hours against a client and hands them to invoicing.
//!
//! It touches nothing in core or in the invoicing module. It adds a tab to the client page,
//! declares a permission, and records billable items through `tradehall_core::billing`, which is
//! everything a third-party module needs to plug into Tradehall.

use laravel::auth::Authenticate;
use laravel::config::{Config, Env, Section};
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use laravel::inertia::{self, Page, props};
use laravel::model::{BelongsTo, create, model, update};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use tradehall_core::billing::{self, NewItem};
use tradehall_core::dashboard::{self, DashboardFuture, Source, Stat, Widget};
use tradehall_core::models::{Client, User};
use tradehall_core::tools::{self, Effect, Invocation, Tool, ToolError};
use tradehall_core::{ClientTab, Manifest, Module, Permission, access};

pub struct Timesheets;

#[derive(Debug, Clone, Section)]
pub struct TimesheetsConfig {
    /// What an hour of logged time bills at.
    #[env("TIMESHEETS_HOURLY_RATE", default = "125.00")]
    pub hourly_rate: String,
}

impl TimesheetsConfig {
    fn rate(&self) -> laravel::Result<Decimal> {
        self.hourly_rate
            .parse()
            .map_err(|_| laravel::abort_with(500, "TIMESHEETS_HOURLY_RATE must be a decimal number."))
    }
}

impl Module for Timesheets {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "timesheets",
            name: "Timesheets",
            version: env!("CARGO_PKG_VERSION"),
            description: "Log hours against a client and bill them through invoicing.",
        }
    }

    fn permissions(&self) -> Vec<Permission> {
        vec![Permission {
            key: "timesheets.time.log",
            label: "Log time",
        }]
    }

    fn client_tabs(&self) -> Vec<ClientTab> {
        vec![ClientTab {
            label: "Time",
            path: "/clients/{client}/time",
            permission: Some("timesheets.time.log"),
        }]
    }

    fn tools(&self) -> Vec<Tool> {
        vec![Tool {
            name: "timesheets_log_time",
            module: "timesheets",
            title: "Log time",
            description: "Log hours worked for a client. The hours become unbilled work at the hourly rate and go \
                          on the client's next invoice.",
            input_schema: || {
                serde_json::json!({
                    "type": "object",
                    "properties": {
                        "client_id": { "type": "integer" },
                        "hours": { "type": ["number", "string"], "description": "Between 0.25 and 24." },
                        "description": { "type": "string" },
                        "worked_on": { "type": "string", "description": "YYYY-MM-DD. Defaults to today." }
                    },
                    "required": ["client_id", "hours", "description"]
                })
            },
            permission: Some("timesheets.time.log"),
            effect: Effect::Write,
            run: |call| Box::pin(log_tool(call)),
        }]
    }

    fn dashboard(&self) -> Vec<Source> {
        vec![Source {
            order: 40,
            permission: Some("timesheets.time.log"),
            load: |user| -> DashboardFuture { Box::pin(week(user)) },
        }]
    }
}

/// 4.50 as "4.5", 3.00 as "3".
fn trim(hours: &Decimal) -> String {
    let text = hours.round(2).to_string();

    if text.contains('.') {
        text.trim_end_matches('0').trim_end_matches('.').to_owned()
    } else {
        text
    }
}

/// Hours the signed-in person logged since Monday, next to the whole team's.
async fn week(user: User) -> laravel::Result<Vec<Widget>> {
    let monday = dashboard::start_of_week(laravel::now().date());
    let entries = TimeEntry::query().filter(TimeEntry::worked_on.ge(monday)).get().await?;
    let zero = || Decimal::from(0_isize);
    let mine = entries
        .iter()
        .filter(|entry| entry.user_id == user.id)
        .fold(zero(), |sum, entry| sum + entry.hours.clone());
    let team = entries.iter().fold(zero(), |sum, entry| sum + entry.hours.clone());

    Ok(vec![
        Stat::hours("Your hours this week", &mine)
            .detail(format!("{} h by the whole team", trim(&team)))
            .widget(),
    ])
}

impl ServiceProvider for Timesheets {
    fn config(&self, config: &mut Config, env: &Env) {
        config.discover(env!("CARGO_CRATE_NAME"), env);
    }

    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));

        app.routing().web(|route| {
            route.middleware(Authenticate).group(|route| {
                route.get("/clients/{client}/time", index);
                route.post("/clients/{client}/time", store);
            });
        });
    }

    async fn boot(&self, app: &laravel::container::Container) -> laravel::Result<()> {
        app.config().section::<TimesheetsConfig>().rate().map(|_| ())
    }
}

#[model]
pub struct TimeEntry {
    pub id: i64,
    pub client_id: i64,
    pub user_id: i64,
    pub worked_on: Date,
    pub hours: Decimal,
    pub description: String,
    pub billable_item_id: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewEntry {
    #[validate(required, today_or_before)]
    pub worked_on: Date,
    #[validate(required, decimal(0, 2), min_value(0.25), max_value(24))]
    pub hours: Decimal,
    #[validate(required, max_length(255))]
    pub description: String,
}

pub async fn index(Authenticated(user): Authenticated<User>, client: Client) -> laravel::Result<Page> {
    access::authorize(&user, "timesheets.time.log").await?;

    let entries = TimeEntry::query()
        .with(TimeEntry::user)
        .filter(TimeEntry::client_id.eq(client.id))
        .order_by(TimeEntry::worked_on.desc())
        .order_by(TimeEntry::id.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "Timesheets/ClientTab",
        props! {
            client,
            entries,
            today => laravel::now().date(),
            hourly_rate => laravel::config().section::<TimesheetsConfig>().hourly_rate.clone(),
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    client: Client,
    Valid(input): Valid<NewEntry>,
) -> laravel::Result<Redirect> {
    access::authorize(&user, "timesheets.time.log").await?;

    log(&user, client.id, input.worked_on, input.hours, input.description).await?;

    inertia::flash("toast", "Time logged.")?;

    Ok(redirect!(index, &client))
}

/// Logs hours and hands them to billing at the configured hourly rate.
pub async fn log(
    user: &User,
    client_id: i64,
    worked_on: Date,
    hours: Decimal,
    description: String,
) -> laravel::Result<TimeEntry> {
    let rate = laravel::config().section::<TimesheetsConfig>().rate()?;

    laravel::db::transaction(async |_| {
        let mut entry = create!(TimeEntry {
            client_id,
            user_id: user.id,
            worked_on,
            hours: hours.clone(),
            description: description.clone(),
        })
        .await?;

        let item = billing::record(NewItem {
            client_id,
            source: "timesheets",
            description: format!("{description} ({worked_on})"),
            quantity: hours.clone(),
            unit_price: rate.clone(),
        })
        .await?;

        update!(entry {
            billable_item_id: item.id
        })
        .await?;

        Ok(entry)
    })
    .await
}

#[derive(serde::Deserialize)]
struct ToolEntry {
    client_id: i64,
    hours: serde_json::Value,
    description: String,
    worked_on: Option<String>,
}

async fn log_tool(call: Invocation) -> Result<serde_json::Value, ToolError> {
    let input: ToolEntry = call.input()?;
    let hours = tools::decimal(&input.hours, "hours")?;
    let today = laravel::now().date();
    let worked_on = tools::date(input.worked_on.as_deref(), "worked_on")?.unwrap_or(today);

    if hours < "0.25".parse().expect("a decimal") || hours > "24".parse().expect("a decimal") {
        return Err(ToolError::InvalidInput("hours must be between 0.25 and 24.".to_owned()));
    }

    if worked_on > today {
        return Err(ToolError::InvalidInput("worked_on can't be in the future.".to_owned()));
    }

    Client::find(input.client_id)
        .await?
        .ok_or_else(|| tools::not_found("client"))?;

    let entry = log(&call.user, input.client_id, worked_on, hours, input.description).await?;

    tools::output(serde_json::json!({ "entry": entry }))
}
