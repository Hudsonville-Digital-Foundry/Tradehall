# Security policy

Tradehall holds client records, invoices, signed contracts, and the keys for the services it connects to, so security reports get priority over feature work.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub: open the repository's **Security** tab and choose **Report a vulnerability** (or go to <https://github.com/Hudsonville-Digital-Foundry/tradehall/security/advisories/new>). Only the maintainers can read the report.

Please don't open a public issue, pull request, or discussion about a vulnerability until a fix is released.

A useful report says:

- which version you ran (Settings > Updates, or the release tag) and how it was installed (install script, Docker image, or a template)
- what an attacker can do, and what access they need first (none, a client portal login, a staff login)
- steps or a request that shows it, against your own install or the demo

## What to expect

Tradehall is maintained by a small team, so these are targets, not guarantees:

- We acknowledge a report within 3 business days.
- We tell you within 10 business days whether we accept it and how severe we think it is.
- We aim to release a fix for a critical or high severity issue within 14 days of accepting it, and for anything else in the next regular release.
- We publish a GitHub security advisory with the fixed version once the fix is out, and credit you there unless you'd rather not be named.

## Supported versions

Tradehall is before 1.0. Fixes go into the latest release only, so stay on the newest version; the built-in updater (see [docs/updating.md](docs/updating.md)) installs it in one click.

| Version | Supported |
| --- | --- |
| Latest 0.x release | Yes |
| Older releases | No |

## Scope

In scope: the code in this repository, the Docker image published from it, and the install script and deploy templates in `deploy/`.

Out of scope:

- vulnerabilities in a dependency that Tradehall doesn't reach (report those upstream; CI already flags reachable ones, see below)
- the public demo's data, which resets on a schedule, and its rate limits
- reports from automated scanners without a working example, missing headers with no shown impact, and social engineering of the maintainers or our clients
- denial of service by sending a large volume of traffic

Please test against your own install or the public demo only. Don't access, change, or delete data that isn't yours, and stop and report as soon as you can show the issue.

## How dependencies are checked

Every pull request that touches Go code runs `govulncheck`, which fails when the code calls a function with a known vulnerability. One that touches the frontend runs `npm audit`. Both are part of the required "CI ok" check, and the same checks run every Monday against `main`, so a newly published advisory turns up even when nobody changed the code. Dependabot opens weekly pull requests for Go modules, npm packages, and GitHub Actions.

## License

Tradehall is open source under the AGPL-3.0 ([LICENSE](LICENSE)).
