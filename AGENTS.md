# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services. `bootstrap/modules.go` lists the installed modules.
- `routes/` — Route definitions (`web.go`, `api.go`, `channels.go`).
- `handlers/` — Request handler packages organized by resource.
- `core/` — Shared models (`core/models`), permission checks (`core/access`), billing intake (`core/billing`), AI tools and signals (`core/tools`, `core/signals`), dashboard widgets (`core/dashboard`), settings, branding, and the `Module` interface with `core.Install`.
- `modules/<id>/` — One Go package per module, with its own migrations, routes, embedded mail views, and React pages under `resources/js/pages/`.
- `deploy/` — The one-line server install script and its compose file, and Fly.io, Coolify, and Dokploy templates. `render.yaml` and `.do/deploy.template.yaml` sit where Render and DigitalOcean look for them. See `docs/deploying.md`.
- `updates/` — The version, release checks, and the `migrate:safely` and `migrate:wait` commands the container runs on start.
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `events/` & `listeners/` — Application events and listeners.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

## Tradehall

This repository is Tradehall, a service business portal, built on Laravel for Go. The application shell (`handlers/`, `routes/`, `bootstrap/`) holds login, setup, the dashboard, clients, the client portal home, settings, and shared Inertia props.

Before adding or changing a module, read `docs/modules.md`. Every feature ships with AI tools: anything staff can do in the UI, Claude (over MCP) and the agents must be able to do too, so a new or changed staff action needs its tool in the same PR, named `<module>_<verb>` for the module's own record or `<module>_<verb>_<noun>` otherwise. `tests/feature/tool_coverage_test.go` fails when a staff route that changes something has no tool listed in `toolsFor` (or a reason in `withoutTools`); a tool that emails or texts a client says so in its description and asks the model to confirm with the user first. Modules offer AI tools and agent signals through the `Module` interface; MCP clients and agents both use them. Don't put module logic in core or the shell, and don't let one module write another module's tables; cross-module work goes through core (for example `core/billing`) or an event the other module listens for (for example `invoicing.InvoicePaid`).

Running tests needs PostgreSQL at the `DATABASE_URL` in `.env`, or SQLite with `DATABASE_URL=sqlite:storage/test.sqlite go test ./...`; CI runs both, so raw SQL must work on both (branch on `db.From(ctx).Dialect()` where they differ; see `docs/sqlite.md`). Module pages live outside `resources/js/pages`, so check them in tests with `tests.Page(res, "Component")` instead of `AssertInertia`. Go's `net/http` route patterns refuse two routes that overlap without one being more specific (such as `/agents/runs/{run}` and `/agents/{agent}/edit`), so pick paths that don't.

The marketing and docs site lives in `site/` (Astro with Starlight, published to GitHub Pages). It renders `docs/*.md`, so keep the docs there, start each with one `# Heading`, link between them as `other.md`, and add new ones to the sidebar in `site/astro.config.mjs`. Tradehall is open source under the AGPL-3.0; public copy can say so.
