# Changelog

What changed in each release, for the people running Tradehall. Each section opens that release's notes on GitHub and under Settings > About and updates.

## 0.3.0

### New

- **Welcome tour.** Everyone gets a short tour on their first sign-in: staff see a stop for each page in their sidebar, and client contacts a tour of the portal. Close it at any point and pick it up from Take the tour at the bottom of the sidebar or with Ctrl+K. The card can shrink to a small bar, and pages leave room for it so nothing ends up underneath. See [Themes and keyboard shortcuts](themes-and-shortcuts.md#the-welcome-tour).
- **Sent email.** Settings > Sent email lists every email Tradehall sent, logged, or couldn't send in the last 30 days, with a preview of each as the client saw it and the server's answer when one failed. Emails that hold a sign-in link keep only their subject and recipients. See [Sending email](sending-email.md#sent-email).
- **Public demo mode.** `TRADEHALL_DEMO=true` turns an install into a public demo with one-click sign-in for an owner, a technician, and a client, hourly resets, per-visitor limits, optional Claude moderation of what visitors save, and nothing sent to email, Stripe, or any other service. It's meant for a server of its own. See [Running a public demo](demo.md), or [try the demo](try-the-demo.md).

### Improved

- The Outstanding total on the Invoices page now subtracts partial payments, so it matches the dashboard.
- When email doesn't arrive, the troubleshooting steps now start at Settings > Sent email.

### Before you update

- One migration runs on start: the sent email table. Rolling back to 0.2.0 leaves it unused.
- People who already use Tradehall see the welcome tour once after updating. Choose Not now to skip it; it stays under Take the tour.
- `mail:prune-sent` deletes sent email older than 30 days every night at 04:30 UTC, so keep the scheduler running.
- The permission to set up email now also lets someone read every email Tradehall sent. Check which roles hold it under Settings > Roles.

## 0.2.0

### New

- **Domains.** Connect Cloudflare accounts with read-only tokens under Settings > Domains, and Tradehall syncs every registration and zone every 6 hours. Assign each domain to a client, choose what the client sees in the portal, and get reminders before a domain that won't renew on its own expires. Renewals can be billed on the client's next invoice; this is off until you turn it on. See [Domains](domains.md).
- **Intake forms and project discussion.** Build forms with text, choices, tables, and file uploads, send them from a client or a project, and let clients save and finish later in the portal. Every project gets a discussion and a file list shared with the client, with staff-only notes. Two templates are included. See [Intake forms and client projects](intake-forms.md).
- **Checks, cash, and bank transfers.** Record a payment on any invoice with how it was paid, a reference, and a staff-only memo. Partial payments leave the rest due, are attached to the Stripe invoice so Stripe asks only for the rest, and clients see their payment history in the portal. See [Invoices, quotes, and payments](invoices-and-payments.md).
- **Paste a theme.** Paste shadcn or tweakcn CSS, JSON, or a tweakcn link under Settings > Theme to preview it in light and dark before applying it.
- **Keyboard shortcuts and quick actions.** `?` lists them, `G` then a letter opens a page, `N` then a letter starts something, and every shortcut can be changed under Settings > Keyboard shortcuts. See [Themes and keyboard shortcuts](themes-and-shortcuts.md).
- **SQLite.** New installs can pick SQLite instead of PostgreSQL for a single small server. Existing installs stay on PostgreSQL. See [SQLite](sqlite.md).
- **Staff open tickets.** New ticket (`N T`) on the Tickets page or a client's Tickets tab logs a request that came in by phone, and emails the client the first message.
- **Client tabs for sales.** A client's page now has Proposals and Contracts tabs, and its Invoices tab lists the client's quotes.
- **Invoice reminders without Stripe.** Tradehall emails clients before and after an invoice's due date when Stripe isn't set up. Pick the days under Settings > Invoicing. With Stripe set up, Stripe's reminders stay in charge. See [Invoices, quotes, and payments](invoices-and-payments.md).
- **More triggers.** Agents can act when an invoice is paid or overdue and when a client accepts or declines a quote. Automations can run when an invoice goes overdue, a project is created or completed, a task is added or moved, a milestone is completed, or time is logged.

### Improved

- Toasts, dialogs, and small animations across the app, all turned off when your device asks for reduced motion.
- Ctrl+K search finds sent forms.
- Automations can run on `support.ticket_updated` when a ticket's status, priority, or assignee changes, for example to follow up on closed tickets.
- Client tabs and portal pages follow the same order as the sidebar.
- Fixed pages that scrolled sideways on phones: writing an automation, a form's answers, and monitoring history.
- Technicians no longer see a link to write an invoice on the dashboard when they can't.
- Status badges on agents, automations, and monitoring read the same way as everywhere else.
- New documentation pages for support tickets, invoices and payments, projects and time, monitoring, and this changelog.

### Before you update

- `TRADEHALL_METRICS_TOKEN` and `AGENTS_KEEP_DAYS` are now listed in `.env.example`. Nothing changes unless you set them.
- Some agent and MCP tools were renamed so every module names them the same way: `contracts_draft`, `contracts_get`, `contracts_list`, `contracts_send`, `proposals_draft`, `proposals_get`, `proposals_list`, `proposals_send`, and `forms_list` (each used to repeat the record's name, such as `contracts_list_contracts`). Saved agents and automation scripts are updated on start. MCP clients pick up the new names when they reconnect; update any prompts or saved instructions that name the old ones.
- Without Stripe, reminders are on by default, so invoices that are already overdue get one reminder each at the first run, 14:00 UTC. To skip that, turn reminders off under Settings > Invoicing right after updating.
- Eight migrations run on start: domains, user preferences, project discussion, forms, invoice payments, invoice reminders, and the two tool renames. Each already-paid invoice gets one payment record so its history isn't empty. Rolling back to 0.1.0 leaves the new tables unused.

## 0.1.0

The first release: clients and the client portal, invoices, recurring invoices and quotes on Stripe Invoicing, support tickets with email-to-ticket, proposals and contracts with e-signatures, projects and timesheets, custom fields, automations, Claude agents and an MCP server, team chat, two-factor sign-in, monitoring, backups to S3-compatible storage, SMTP and SendGrid email, white labeling, and updates from the settings page.
