# Contributing to Tradehall

Thanks for helping. Tradehall is a Laravel for Go app with an Inertia, React, and TypeScript frontend. `AGENTS.md` describes the layout, and [docs/running-locally.md](docs/running-locally.md) gets it running.

## Bugs and ideas

Issues are turned off. Send a pull request instead, written by you or your agent:

- **A bug:** a failing test that shows it is the best report, with the fix if you have one. Say what you did, what you expected, and what happened, plus your version and how you run it.
- **A small idea:** a pull request that makes the change and says what you were trying to get done.
- **A large idea:** start a [discussion](https://github.com/Hudsonville-Digital-Foundry/tradehall/discussions) first, so we can talk it through before anyone writes it.

## Before you open a pull request

- Read [docs/modules.md](docs/modules.md) before adding or changing a module.
- Run `go vet ./...`, `gofmt -l .`, and `go test ./...`. CI runs the tests on PostgreSQL and SQLite, so raw SQL has to work on both (`DATABASE_URL=sqlite:storage/test.sqlite go test ./...` runs them on SQLite).
- For frontend changes, run `npm run types:check` and `npm run check`.
- Update the page under `docs/` that describes what you changed.

## Every feature ships with AI tools

Owners run their business from Claude over MCP and from Tradehall's own agents, so anything staff can do in the UI should be something an assistant can do too. A pull request that adds or changes a staff action adds or changes its tool in the same PR:

- Name it `<module>_<verb>` when it acts on the module's own record (`contracts_send`) and `<module>_<verb>_<noun>` otherwise (`invoicing_send_quote`).
- Give a new kind of record tools to list, read, create, and change it.
- Call the module's own domain functions, so events, activity, and email happen as they do from the UI.
- Say in the description when it emails, texts, or invoices a client, or shows something in their portal, and ask the model to confirm with the user first.
- List the route and its tool in `toolsFor` in `tests/feature/tool_coverage_test.go`. That test fails on any staff route that changes something without a tool, or without a reason in `withoutTools` for keeping it in the UI.

[docs/modules.md](docs/modules.md) ("Tools for AI agents and MCP clients") has the details.

## AI-assisted contributions

Most of Tradehall is written with AI coding agents, and contributions made that way are welcome. You're responsible for what you send: read the diff, run the checks, and say in the pull request if an agent wrote most of it. AGENTS.md is written for agents too, so point yours at it.

## Security problems

Don't open a public pull request or discussion about a vulnerability. [SECURITY.md](SECURITY.md) explains how to report one privately. CI runs `govulncheck` and `npm audit` on every pull request as part of "CI ok", so a dependency bump that pulls in a known vulnerability fails there.

## License

By contributing, you agree that your contribution is licensed under the AGPL-3.0 ([LICENSE](LICENSE)), the same as the rest of Tradehall.
