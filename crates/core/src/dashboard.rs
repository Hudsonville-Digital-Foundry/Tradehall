//! The staff dashboard.
//!
//! Core and each module add numbers and short lists through
//! [`Module::dashboard`](crate::Module::dashboard). A [`Source`] runs only for users holding its
//! permission, so a technician never sees billing totals they can't open.

use std::future::Future;
use std::pin::Pin;

use laravel::numeric::Decimal;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{BillableItem, User};

pub type DashboardFuture = Pin<Box<dyn Future<Output = laravel::Result<Vec<Widget>>> + Send>>;

/// One module's contribution to the dashboard.
#[derive(Clone, Copy)]
pub struct Source {
    /// Lower comes first. Core's sources use multiples of 10, so a module can sit between them.
    pub order: u16,
    /// The permission a user needs to see this source's widgets. `None` shows them to all staff.
    pub permission: Option<&'static str>,
    pub load: fn(User) -> DashboardFuture,
}

#[derive(Clone, Debug, Serialize)]
#[serde(tag = "kind", rename_all = "snake_case")]
pub enum Widget {
    Stat(Stat),
    List(List),
}

/// How the dashboard writes a stat's value.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Format {
    Number,
    Money,
    Hours,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Tone {
    #[default]
    Neutral,
    /// Something a person should act on, such as overdue invoices.
    Attention,
    Good,
}

/// A headline number, such as the total owed.
#[derive(Clone, Debug, Serialize)]
pub struct Stat {
    pub label: String,
    pub value: Value,
    pub format: Format,
    pub detail: Option<String>,
    pub href: Option<String>,
    pub tone: Tone,
}

impl Stat {
    pub fn count(label: impl Into<String>, value: u64) -> Self {
        Self::new(label, json!(value), Format::Number)
    }

    pub fn money(label: impl Into<String>, value: &Decimal) -> Self {
        Self::new(label, json!(value.to_string()), Format::Money)
    }

    pub fn hours(label: impl Into<String>, value: &Decimal) -> Self {
        Self::new(label, json!(value.to_string()), Format::Hours)
    }

    fn new(label: impl Into<String>, value: Value, format: Format) -> Self {
        Self {
            label: label.into(),
            value,
            format,
            detail: None,
            href: None,
            tone: Tone::Neutral,
        }
    }

    pub fn detail(mut self, detail: impl Into<String>) -> Self {
        self.detail = Some(detail.into());
        self
    }

    pub fn href(mut self, href: impl Into<String>) -> Self {
        self.href = Some(href.into());
        self
    }

    /// Marks the stat for attention when `needs_attention` holds.
    pub fn attention_if(mut self, needs_attention: bool) -> Self {
        if needs_attention {
            self.tone = Tone::Attention;
        }
        self
    }

    pub fn widget(self) -> Widget {
        Widget::Stat(self)
    }
}

/// A short list of records to act on, such as tickets waiting on staff.
#[derive(Clone, Debug, Serialize)]
pub struct List {
    pub title: String,
    /// Where "View all" goes.
    pub href: Option<String>,
    /// Shown when there are no items.
    pub empty: String,
    pub items: Vec<Item>,
}

impl List {
    pub fn new(title: impl Into<String>, empty: impl Into<String>, items: Vec<Item>) -> Self {
        Self {
            title: title.into(),
            href: None,
            empty: empty.into(),
            items,
        }
    }

    pub fn href(mut self, href: impl Into<String>) -> Self {
        self.href = Some(href.into());
        self
    }

    pub fn widget(self) -> Widget {
        Widget::List(self)
    }
}

#[derive(Clone, Debug, Serialize)]
pub struct Item {
    pub title: String,
    pub detail: String,
    pub href: String,
    pub badge: Option<Badge>,
}

impl Item {
    pub fn new(title: impl Into<String>, detail: impl Into<String>, href: impl Into<String>) -> Self {
        Self {
            title: title.into(),
            detail: detail.into(),
            href: href.into(),
            badge: None,
        }
    }

    pub fn badge(mut self, label: impl Into<String>, tone: Tone) -> Self {
        self.badge = Some(Badge {
            label: label.into(),
            tone,
        });
        self
    }
}

#[derive(Clone, Debug, Serialize)]
pub struct Badge {
    pub label: String,
    pub tone: Tone,
}

/// Core's own widgets.
pub(crate) fn core_sources() -> Vec<Source> {
    vec![Source {
        order: 25,
        permission: Some("clients.view"),
        load: |_user| Box::pin(unbilled()),
    }]
}

async fn unbilled() -> laravel::Result<Vec<Widget>> {
    let items = BillableItem::query()
        .filter(BillableItem::billed_at.is_null())
        .get()
        .await?;
    let total = items
        .iter()
        .fold(Decimal::from(0_isize), |sum, item| sum + item.amount());
    let clients = {
        let mut ids: Vec<i64> = items.iter().map(|item| item.client_id).collect();
        ids.sort_unstable();
        ids.dedup();
        ids.len()
    };

    let detail = match clients {
        0 => "Nothing waiting to bill".to_owned(),
        1 => "For 1 client".to_owned(),
        n => format!("For {n} clients"),
    };

    Ok(vec![
        Stat::money("Unbilled work", &total)
            .detail(detail)
            .href("/invoices/create")
            .widget(),
    ])
}

/// Day-of-week aware start of the current week (Monday), for "this week" numbers.
pub fn start_of_week(today: laravel::time::civil::Date) -> laravel::time::civil::Date {
    use laravel::prelude::*;

    let back = i64::from(today.weekday().to_monday_zero_offset());

    today.checked_sub(back.days()).unwrap_or(today)
}
