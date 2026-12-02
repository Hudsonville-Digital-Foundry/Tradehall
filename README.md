# Tradehall

Tradehall is a management portal for service businesses: clients, invoicing, and support in one place, with a module system so other developers (or their AI agents) can add the rest of what a service business needs.

This is a proof of concept built on [Laravel for Rust](https://laravel.com/rust) 0.1, which is in beta. Expect the framework's API to change before 1.0.

## What's in it

- **Core** (`crates/core`): users, clients, roles and permissions, billing intake, and the module contract.
- **Invoicing** (`modules/invoicing`): invoices with line items, recorded payments, and invoicing other modules' unbilled work.
- **Support** (`modules/support`): tickets with threaded replies, internal notes, status, priority, and assignee.
- **Timesheets** (`modules/timesheets`): a small sample module that logs hours on a client and sends them to billing. It exists to prove a module can plug in without touching core or invoicing.
- **Client portal**: client contacts log in to see their invoices and open or reply to tickets.

Read [docs/modules.md](docs/modules.md) before writing a module.

## Running it locally

You need Rust 1.99 or later, Node.js 22 or later, and PostgreSQL.

```shell
cp .env.example .env
npm install
cargo run -- key:generate
cargo run -- migrate        # add --force to create the database
cargo run -- db:seed        # demo data
npm run build               # or `npm run dev` for Vite with hot reload
cargo run                   # http://127.0.0.1:8000
```

If you have the `laravel` CLI installed, `laravel dev` runs the server, a queue worker, and Vite together.

Demo logins (password `password` for all of them):

| Email | Who |
| --- | --- |
| `owner@tradehall.test` | Owner, every permission |
| `tech@tradehall.test` | Technician: tickets, time, read-only invoices |
| `client@tradehall.test` | Portal contact at Lakeshore Insurance Agency |

## Checks

```shell
cargo test                                         # feature tests, needs PostgreSQL
cargo clippy --workspace --all-targets -- -D warnings
cargo fmt --all --check
npm run types:check && npm run check
```

## License

Not decided yet. The repository is private until it is.
