# Changelog

What changed in each release, for the people running Tradehall. Each section opens that release's notes on GitHub and under Settings > About and updates.

## 0.2.0

### New

- **Domains.** Connect Cloudflare accounts with read-only tokens under Settings > Domains, and Tradehall syncs every registration and zone every 6 hours. Assign each domain to a client, choose what the client sees in the portal, and get reminders before a domain that won't renew on its own expires. Renewals can be billed on the client's next invoice; this is off until you turn it on. See [Domains](domains.md).
- **Intake forms and project discussion.** Build forms with text, choices, tables, and file uploads, send them from a client or a project, and let clients save and finish later in the portal. Every project gets a discussion and a file list shared with the client, with staff-only notes. Two templates are included. See [Intake forms and client projects](intake-forms.md).
- **Checks, cash, and bank transfers.** Record a payment on any invoice with how it was paid, a reference, and a staff-only memo. Partial payments leave the rest due, and clients see their payment history in the portal. See [Invoices, quotes, and payments](invoices-and-payments.md).
- **Paste a theme.** Paste shadcn or tweakcn CSS, JSON, or a tweakcn link under Settings > Theme to preview it in light and dark before applying it.
- **Keyboard shortcuts and quick actions.** `?` lists them, `G` then a letter opens a page, `N` then a letter starts something, and every shortcut can be changed under Settings > Keyboard shortcuts. See [Themes and keyboard shortcuts](themes-and-shortcuts.md).
- **SQLite.** New installs can pick SQLite instead of PostgreSQL for a single small server. Existing installs stay on PostgreSQL. See [SQLite](sqlite.md).
- **Staff open tickets.** New ticket (`N T`) on the Tickets page or a client's Tickets tab logs a request that came in by phone, and emails the client the first message.
- **Client tabs for sales.** A client's page now has Proposals and Contracts tabs, and its Invoices tab lists the client's quotes.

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
- Partial payments are not sent to Stripe yet. While part of an invoice is paid, Stripe's hosted page and reminders still ask for the full amount. Recording the rest closes the Stripe invoice.
- Five migrations run on start: domains, user preferences, project discussion, forms, and invoice payments. Each already-paid invoice gets one payment record so its history isn't empty. Rolling back to 0.1.0 leaves the new tables unused.

## 0.1.0

The first release: clients and the client portal, invoices, recurring invoices and quotes on Stripe Invoicing, support tickets with email-to-ticket, proposals and contracts with e-signatures, projects and timesheets, custom fields, automations, Claude agents and an MCP server, team chat, two-factor sign-in, monitoring, backups to S3-compatible storage, SMTP and SendGrid email, white labeling, and updates from the settings page.
