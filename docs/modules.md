# Writing a Tradehall module

A module is a Rust crate that plugs into Tradehall. It can add pages, database tables, permissions, sidebar entries, client tabs, and client portal pages, and it can reuse core's clients, users, permissions, and billing. `modules/timesheets` is the smallest complete example. Read it first. `modules/projects` is a fuller one that also listens for another module's events.

## How modules load

Laravel for Rust compiles every package into the application binary; nothing loads at runtime. A module therefore ships as a crate, and an installation chooses its modules at build time:

1. Add the crate to the root `Cargo.toml`.
2. List its provider in `src/modules.rs`.

```rust
tradehall_core::install!(providers, [
    tradehall_invoicing::Invoicing,
    tradehall_support::Support,
    tradehall_timesheets::Timesheets,
]);
```

Out-of-process apps (a REST API, webhooks, embedded panels) are planned for third parties who can't or shouldn't compile into the binary. They will use the same permission keys and entity IDs.

## The contract

Expose one unit struct that implements two traits:

- `tradehall_core::Module` tells Tradehall how to present the module: its manifest, the permission keys it checks, staff sidebar entries, client portal entries, client tabs, invoice actions, dashboard widgets, AI tools, and signals. Every method except `manifest` has a default.
- `laravel::foundation::ServiceProvider` registers what the module runs: routes, migrations, config sections, commands, listeners, and services. See the Laravel for Rust [package guide](https://laravel.com/rust/docs/packages).

```rust
impl Module for Timesheets {
    fn manifest(&self) -> Manifest { /* id, name, version, description */ }

    fn permissions(&self) -> Vec<Permission> {
        vec![Permission { key: "timesheets.time.log", label: "Log time" }]
    }

    fn client_tabs(&self) -> Vec<ClientTab> {
        vec![ClientTab { label: "Time", path: "/clients/{client}/time", permission: Some("timesheets.time.log") }]
    }
}
```

## Rules

- **Permissions.** Name keys `<module>.<thing>.<verb>`, such as `invoicing.invoices.manage`. Check them in every staff handler with `tradehall_core::access::authorize(&user, "...")`. A role holding `*` passes every check.
- **Client portal.** Portal users are `User`s with a `client_id`. Check ownership with `user.belongs_to_client(record.client_id)` and answer `404`, not `403`, so a contact can't probe for other clients' records.
- **Routes.** Wrap them in `route.middleware(Authenticate).group(...)`. Put portal routes under `/portal/` and client tabs under `/clients/{client}/`.
- **Tables.** Ship migrations in `database/migrations/` with a `build.rs` that reruns on changes (copy timesheets'). Name migration files with a timestamp after core's `2026_12_02_000000` so they run after the tables they reference.
- **Billing.** Never write to invoicing's tables. Hand billable work to `tradehall_core::billing::record`, and invoicing will pick it up. The `source` you pass shows on the client's Invoices tab.
- **Activity.** Record what happened to a client with `tradehall_core::activity::record`. Staff see every entry on the client page; set `visible_to_client` for entries the client should see on their portal home.
- **Config.** Derive `laravel::config::Section` and call `config.discover(env!("CARGO_CRATE_NAME"), env)` in your provider's `config` hook. Fail fast on bad values in `boot`.
- **Dependencies.** Depend on `laravel-rust` with `default-features = false` and only the features you use (`database`, `inertia`), plus `tradehall-core`.

## Settings

A module adds pages under Settings with `Module::settings`. Put the user's own preferences in `SettingsGroup::Account` and business-wide controls in `SettingsGroup::Business`, guarded by a permission. Account sections without a permission show to client contacts too, unless you set `staff_only`. MCP's AI connections page is the example.

```rust
fn settings(&self) -> Vec<SettingsSection> {
    vec![SettingsSection {
        label: "Ticket rules",
        href: "/settings/support",
        description: "Auto-close and assignment rules.",
        group: SettingsGroup::Business,
        permission: Some("support.settings.manage"),
        staff_only: true,
    }]
}
```

Register the routes yourself under `/settings/<module>`, and render the page with `@/layouts/SettingsLayout`, which draws the settings menu beside the page on wide screens and a link back to it on phones. To store values an admin changes at runtime, use `tradehall_core::settings::{get, put, forget}` with keys named `<module>.<thing>`, rather than a table of your own. Keep secrets such as API keys in a config section read from the environment.

## Branding

Anything a client sees should read the business's name, logo, colour, and support contacts from `tradehall_core::branding::current()`, not from `APP_NAME`, so installations can white-label Tradehall. Pages get it as the shared `brand` prop, and primary buttons and `bg-brand`/`text-brand` classes follow the accent colour.

## Payment providers

A payment provider is a module that adds `invoice_actions`, buttons on an unpaid invoice in the client portal. Each button posts to the provider's own route, with `{invoice}` replaced by the invoice's ID. When the money arrives, the provider calls `tradehall_invoicing::billing::mark_paid`, which fires `InvoicePaid` and does nothing if the invoice is already paid, so call it from both a return page and a webhook. `modules/stripe` is the example.

## Tools for AI agents and MCP clients

A module offers actions to AI through `Module::tools`. The same list backs the MCP server (`modules/mcp`), where Claude or another MCP client works as a signed-in staff member, and the agents module (`modules/agents`), where each agent works as its own staff account. Write each tool once and both get it.

```rust
fn tools(&self) -> Vec<Tool> {
    vec![Tool {
        name: "timesheets_log_time",          // prefixed with the module ID, snake_case, 64 characters at most
        module: "timesheets",
        title: "Log time",
        description: "Log hours worked for a client...", // written for the model that calls it
        input_schema: || json!({ "type": "object", "properties": { ... }, "required": [...] }),
        permission: Some("timesheets.time.log"),
        effect: Effect::Write,                // Read, or Write for anything that changes data
        run: |call| Box::pin(log_tool(call)),
    }]
}
```

- `run` gets an `Invocation` with the calling `user` and the JSON `arguments`. Read them with `call.input::<T>()`, and use `tools::decimal` and `tools::date` for amounts and dates, which models send as numbers or strings.
- Return `Ok(json)` or a `ToolError`. An error reaches the model as a tool error it can read and correct, so write messages for it: "due_on can't be in the past."
- The registry checks `permission` before `run`, and only staff ever get tools. Check record-level rules inside `run`, as a handler would.
- Call the module's own domain functions so events, activity, and email happen as they do from the UI.
- Mark a tool `Effect::Write` if it changes anything. Agents can be set to hold write tools for a person's approval.

## Dashboard widgets

The staff dashboard is built from `Module::dashboard`. Return one or more `tradehall_core::dashboard::Source`s, each with an `order` (core's unbilled-work stat is 25; support 10, invoicing 20, projects 30, timesheets 40, agents 50), the `permission` a user needs to see it, and a `load` function that gets the signed-in user and returns widgets:

- `Stat::count`, `Stat::money` or `Stat::hours` for a headline number, with `.detail(..)` for one line under it, `.href(..)` to link the card, and `.attention_if(..)` when someone should act on it.
- `List::new(title, empty_text, items)` for up to five records to act on, each an `Item` with a title, a detail line, a link, and an optional badge. Add `.href(..)` for "View all".

Keep loads quick: they run on every dashboard visit. Show only what a person can act on from the dashboard or one click away. A source that fails is logged and left out, so it can't take the dashboard down. `modules/support/src/dashboard.rs` is a short example.

## Signals for agents

A signal is a moment agents can act on, such as `support.ticket_opened`. List the ones a module sends in `Module::signals` so the agent form offers them, and send them with `tradehall_core::signals::send(key, client_id, summary, data)`, usually from a listener of the module's own event. The summary becomes the agent's task, so write it in plain language with the client's own words, and put record IDs in `data`. Don't signal for actions staff or agents took, or an agent can trigger itself.

## Events

Modules talk to each other through events, never through each other's tables. A module publishes its events in a public `events` module, and dispatches them from its domain functions, not its handlers, so every path that changes the data fires them:

| Module | Events |
| --- | --- |
| Invoicing | `InvoiceIssued`, `InvoicePaid` |
| Support | `TicketOpened`, `TicketReplied` (not fired for internal notes) |

To react to another module's event, depend on its crate and write a `#[listener]`. Projects does this to mark milestones paid when their invoice is paid:

```rust
#[listener]
pub async fn mark_milestones_paid(event: Event<InvoicePaid>) -> laravel::Result<()> {
    delivery::mark_paid(&event.invoice.number).await
}
```

Turn on listener discovery in your provider's `register` with `app.events().discover(env!("CARGO_CRATE_NAME"))`, or `app.discover(..)` if the crate also has console commands. A dependency on another module makes that module required, so only add one when your module has no reason to exist without it.

Events dispatched inside a database transaction run their listeners after it commits. A listener's error is returned to whoever dispatched the event, so queue slow or fallible work such as email (`mail::to(..).queue(..)`) rather than sending it inline.

## Email, printable pages, and schedules

- **Email.** Write a `#[derive(Mailable)]` struct whose view lives in your crate's `resources/views/mail/`, register the views with `app.views().namespace("<id>", laravel::embed!("resources/views"))`, and name the view `<id>::mail.<name>`. `tradehall_core::models::Client::recipients` gives the addresses for a client: its portal contacts, or the client's own email when it has none.
- **Standalone pages.** For something that isn't an Inertia page, such as invoicing's print view, return `view("<id>::<name>", data! { .. })`.
- **Schedules.** Write a `#[command]` and schedule it in `register` with `app.schedule().command("<id>:<name>").daily_at("06:00")`. Keep the work in a plain `pub async fn` so tests call it directly, as `invoicing::recurring::issue_due` does.
- Add `cargo::rerun-if-changed=resources/views` to `build.rs`, because the views are embedded at compile time.

## Pages

Pages are React components rendered through Inertia. Put them in `modules/<id>/resources/js/pages/<Name>/`, and render them by that path, such as `inertia::render("Timesheets/ClientTab", ...)`. The app's Vite build finds module pages on its own.

Import the shared building blocks with the `@/` alias:

- `@/layouts/AppLayout` for a normal page, or `@/layouts/ClientLayout` for a client tab (it draws the client header and every module's tabs).
- `@/components/ui` for panels, tables, buttons, fields, and badges.
- `@/lib/format` for money and dates.

Known gap: Laravel for Rust's `assert_inertia().component(..)` only looks for page files in `resources/js/pages`, so module tests assert on props instead. Modules published to crates.io will also need a step that copies their pages into the app's build. Both are fine for modules that live in this workspace.

## Tests

Feature tests live in the root `tests/` directory, because they need the whole application. `app::testing` has helpers: `owner()`, `staff_with(&["perm"])`, and `contact_of(&client)`. Cover the unauthenticated, forbidden, invalid, and happy paths for each route.
