//! Starting points offered when creating an agent. Everything in them can be changed after.

use serde::Serialize;

use crate::models::AgentTool;

#[derive(Clone, Debug, Serialize)]
pub struct Preset {
    pub key: &'static str,
    pub name: &'static str,
    pub description: &'static str,
    pub instructions: &'static str,
    pub tools: Vec<AgentTool>,
    pub signals: Vec<&'static str>,
    pub intake: bool,
}

fn tool(name: &str, approval: bool) -> AgentTool {
    AgentTool {
        name: name.to_owned(),
        approval,
    }
}

pub fn all() -> Vec<Preset> {
    vec![
        Preset {
            key: "support",
            name: "Support triage",
            description: "Reads each new ticket and client reply, sets priority, leaves an internal note, and \
                          drafts a reply for a person to approve.",
            instructions: "When a client opens a ticket or replies to one:\n\
                1. Read the ticket and the client's recent activity, open invoices, and projects.\n\
                2. Set the priority: urgent if the business can't work (email, internet, or payments down), high \
                if one person can't work, normal otherwise.\n\
                3. Leave an internal note with the likely cause, what to check first, and anything relevant from \
                the client's history.\n\
                4. Draft a short, friendly reply to the client that acknowledges the problem and gives one clear \
                next step. Never promise a time you can't see in the records.\n\
                Don't close tickets.",
            tools: vec![
                tool("support_get_ticket", false),
                tool("support_list_tickets", false),
                tool("clients_get", false),
                tool("invoicing_list_invoices", false),
                tool("projects_list", false),
                tool("support_update_ticket", false),
                tool("support_reply", true),
            ],
            signals: vec!["support.ticket_opened", "support.client_replied"],
            intake: false,
        },
        Preset {
            key: "intake",
            name: "Website intake",
            description: "Takes requests from the public intake form, matches or adds the client, and opens a \
                          ticket with a clean summary.",
            instructions: "Each run is one inquiry from the website form.\n\
                1. Search for an existing client by the email domain, business name, and phone number.\n\
                2. If none matches, add the client with the details given.\n\
                3. Open a ticket for the client. Write a clear subject, restate the request in plain language, \
                and list the contact's name, email, and phone so staff can reach them.\n\
                4. Use urgent priority only for an outage that stops the business from working.\n\
                If the message is spam or not a request for service, do nothing and say so in your summary.",
            tools: vec![
                tool("clients_search", false),
                tool("clients_get", false),
                tool("clients_create", false),
                tool("support_open_ticket", false),
            ],
            signals: vec![],
            intake: true,
        },
        Preset {
            key: "assistant",
            name: "Back-office assistant",
            description: "Run by hand for jobs like summarizing what's overdue or catching up on tickets. Any \
                          change waits for approval.",
            instructions: "Help the staff with whatever they ask. Read as much as you need. Anything that changes \
                records or emails a client needs approval, so explain each queued action clearly.",
            tools: vec![
                tool("clients_search", false),
                tool("clients_get", false),
                tool("invoicing_list_invoices", false),
                tool("invoicing_get_invoice", false),
                tool("invoicing_summary", false),
                tool("support_list_tickets", false),
                tool("support_get_ticket", false),
                tool("projects_list", false),
                tool("projects_get", false),
                tool("support_reply", true),
                tool("support_update_ticket", true),
                tool("projects_add_task", true),
                tool("projects_move_task", true),
                tool("invoicing_create_invoice", true),
            ],
            signals: vec![],
            intake: false,
        },
    ]
}
