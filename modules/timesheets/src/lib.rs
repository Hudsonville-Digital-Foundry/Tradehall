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
use tradehall_core::models::{Client, User};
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

    let rate = laravel::config().section::<TimesheetsConfig>().rate()?;

    laravel::db::transaction(async |_| {
        let mut entry = create!(TimeEntry {
            client_id: client.id,
            user_id: user.id,
            worked_on: input.worked_on,
            hours: input.hours.clone(),
            description: input.description.clone(),
        })
        .await?;

        let item = billing::record(NewItem {
            client_id: client.id,
            source: "timesheets",
            description: format!("{} ({})", input.description, input.worked_on),
            quantity: input.hours.clone(),
            unit_price: rate.clone(),
        })
        .await?;

        update!(entry {
            billable_item_id: item.id
        })
        .await
    })
    .await?;

    inertia::flash("toast", "Time logged.")?;

    Ok(redirect!(index, &client))
}
