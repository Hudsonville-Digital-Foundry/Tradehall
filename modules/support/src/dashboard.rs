//! Support's dashboard widgets: what's waiting on staff, and the tickets to answer first.

use tradehall_core::dashboard::{DashboardFuture, Item, List, Source, Stat, Tone, Widget};
use tradehall_core::models::User;

use crate::models::{Priority, Status, Ticket};

pub fn sources() -> Vec<Source> {
    vec![Source {
        order: 10,
        permission: Some("support.tickets.view"),
        load: |user| -> DashboardFuture { Box::pin(load(user)) },
    }]
}

async fn load(user: User) -> laravel::Result<Vec<Widget>> {
    let waiting = Ticket::query()
        .with(Ticket::client)
        .filter(Ticket::status.eq(Status::Open))
        .order_by(Ticket::updated_at)
        .get()
        .await?;
    let mine = waiting
        .iter()
        .filter(|ticket| ticket.assignee_id == Some(user.id))
        .count();
    let pressing = waiting
        .iter()
        .filter(|ticket| matches!(ticket.priority, Priority::High | Priority::Urgent))
        .count();

    let detail = match (pressing, mine) {
        (0, 0) => "None assigned to you".to_owned(),
        (0, mine) => format!("{mine} assigned to you"),
        (pressing, 0) => format!("{pressing} urgent or high priority"),
        (pressing, mine) => format!("{pressing} urgent or high, {mine} yours"),
    };

    let mut first: Vec<&Ticket> = waiting.iter().collect();
    // Most urgent first, then whoever has waited longest.
    first.sort_by_key(|ticket| std::cmp::Reverse(rank(ticket.priority)));
    let items = first
        .into_iter()
        .take(5)
        .map(|ticket| {
            let item = Item::new(
                ticket.subject.clone(),
                format!("{} · #{}", ticket.client.name, ticket.id),
                format!("/tickets/{}", ticket.id),
            );

            match ticket.priority {
                Priority::Urgent => item.badge("Urgent", Tone::Attention),
                Priority::High => item.badge("High", Tone::Attention),
                _ if ticket.assignee_id.is_none() => item.badge("Unassigned", Tone::Neutral),
                _ => item,
            }
        })
        .collect();

    Ok(vec![
        Stat::count("Tickets waiting on staff", waiting.len() as u64)
            .detail(detail)
            .href("/tickets?status=open")
            .attention_if(pressing > 0)
            .widget(),
        List::new("Tickets to answer", "No client is waiting on a reply.", items)
            .href("/tickets?status=open")
            .widget(),
    ])
}

fn rank(priority: Priority) -> u8 {
    match priority {
        Priority::Low => 0,
        Priority::Normal => 1,
        Priority::High => 2,
        Priority::Urgent => 3,
    }
}
