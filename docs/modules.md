# Writing a Tradehall module

A module is a Rust crate that plugs into Tradehall. It can add pages, database tables, permissions, sidebar entries, client tabs, and client portal pages, and it can reuse core's clients, users, permissions, and billing. `modules/timesheets` is the smallest complete example. Read it first.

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

- `tradehall_core::Module` tells Tradehall how to present the module: its manifest, the permission keys it checks, staff sidebar entries, client portal entries, and client tabs. Every method except `manifest` has a default.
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
- **Config.** Derive `laravel::config::Section` and call `config.discover(env!("CARGO_CRATE_NAME"), env)` in your provider's `config` hook. Fail fast on bad values in `boot`.
- **Dependencies.** Depend on `laravel-rust` with `default-features = false` and only the features you use (`database`, `inertia`), plus `tradehall-core`.

## Pages

Pages are React components rendered through Inertia. Put them in `modules/<id>/resources/js/pages/<Name>/`, and render them by that path, such as `inertia::render("Timesheets/ClientTab", ...)`. The app's Vite build finds module pages on its own.

Import the shared building blocks with the `@/` alias:

- `@/layouts/AppLayout` for a normal page, or `@/layouts/ClientLayout` for a client tab (it draws the client header and every module's tabs).
- `@/components/ui` for panels, tables, buttons, fields, and badges.
- `@/lib/format` for money and dates.

Known gap: Laravel for Rust's `assert_inertia().component(..)` only looks for page files in `resources/js/pages`, so module tests assert on props instead. Modules published to crates.io will also need a step that copies their pages into the app's build. Both are fine for modules that live in this workspace.

## Tests

Feature tests live in the root `tests/` directory, because they need the whole application. `app::testing` has helpers: `owner()`, `staff_with(&["perm"])`, and `contact_of(&client)`. Cover the unauthenticated, forbidden, invalid, and happy paths for each route.
