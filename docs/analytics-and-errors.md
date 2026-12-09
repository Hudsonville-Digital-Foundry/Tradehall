# Analytics and errors

Tradehall connects to two self-hosted services for the [websites](websites.md) you look after:

- **Umami** counts visitors without cookies. Each website's page shows its visitors, page views, bounce rate, average visit, and top pages over the last 30 days, and clients see the totals in the portal.
- **Bugsink** collects errors from any app that uses a Sentry SDK. Each website's page shows its open issues, how many errors came in over the last day, and links to each issue. Errors can carry details about the site's visitors, so they stay with staff.

Both are optional modules, and neither sends anything until you connect it.

## Connecting

Open **Settings > Integrations** and fill in the card.

**Umami** (3.5 or later):

1. In Umami, create an API key for Tradehall in your account settings. Keys start with `umami_`.
2. Enter **Umami address**: where this server reaches Umami's API, such as `https://stats.example.com`. Tradehall uses only the `/api/websites` paths, so a public host that answers those and the tracking script is enough. The Umami dashboard can stay behind a login proxy.
3. Enter **Dashboard address** when staff open Umami somewhere else, such as `https://umami.internal.example.com`. Links on website pages go there.
4. Enter **Tracking script** when sites load the script from another address. It defaults to the Umami address plus `/script.js`.

**Bugsink** (2.6 or later):

1. In Bugsink, open **Tokens** and create a global token with `projects:read` and `issues:read`. Add `projects:manage` and `teams:read` to create projects from Tradehall.
2. Enter **Bugsink address**: where this server reaches Bugsink's API. Tradehall uses only the `/api/canonical/0/` paths.
3. Enter **Dashboard address** when staff open Bugsink somewhere else.
4. Enter **Address in DSNs** when sites send errors to a public host that Bugsink's own DSNs don't show. Tradehall swaps it into each DSN it shows you.

Tradehall checks the key or token by listing your sites or projects before it saves. Both are encrypted with `APP_KEY`. To set them in the environment instead, use `UMAMI_URL`, `UMAMI_API_KEY`, `UMAMI_DASHBOARD_URL`, `UMAMI_SCRIPT_URL`, `BUGSINK_URL`, `BUGSINK_TOKEN`, `BUGSINK_DASHBOARD_URL`, and `BUGSINK_INGEST_URL`. A key or token there wins and locks the card.

## Linking a website

Once a service is connected, every website's page gets a **Visitors** or **Errors** section. Until the website is linked, it says so and offers **Link to Umami** or **Link to Bugsink**. That page lets anyone with `websites.websites.manage` on the website:

- **Link** it to an existing site or project. Tradehall suggests the Umami site with the same domain (ignoring `www.`), or the Bugsink project named for the domain or the website, when exactly one matches.
- **Create** a new one. Umami gets a site named "Client: Website" for the website's domain. Bugsink gets a project named for the domain, in its only team or else the first by name.
- **Unlink** it. The site or project and its data stay in Umami or Bugsink.

The same page shows what to put in the site: Umami's tracking tag for the site's `<head>`, and Bugsink's DSN for the site's Sentry SDK (`SENTRY_DSN` in Tradehall itself and most frameworks).

Figures are kept for ten minutes (Umami) or two minutes (Bugsink), so opening a page doesn't ask the service every time. If a service can't be reached, its section says so and the rest of the page still loads.

## In the portal

Client contacts who can see their websites in the portal also see each linked site's visitors, page views, bounce rate, and average visit over the last 30 days. They don't see the top pages, links into Umami, or anything from Bugsink.

## Agents and MCP

| Tool | Does |
| --- | --- |
| `umami_list_sites` | Lists Umami's sites and the websites linked to each |
| `umami_get_stats` | A linked website's traffic over 1 to 90 days, with the period before and top pages |
| `umami_link` | Links a website to an Umami site, or the one with its domain |
| `umami_create_site` | Creates an Umami site for a website, links it, and returns the tracking tag |
| `umami_unlink` | Unlinks a website from Umami |
| `bugsink_list_projects` | Lists Bugsink's projects and the websites linked to each |
| `bugsink_list_issues` | A linked website's issues by state (open, unresolved, resolved, muted, all) and its errors over the last day |
| `bugsink_link` | Links a website to a Bugsink project, or the one named for it |
| `bugsink_create_project` | Creates a Bugsink project for a website, links it, and returns the DSN |
| `bugsink_unlink` | Unlinks a website from Bugsink |

The list and read tools need `websites.websites.view`; the rest need `websites.websites.manage`. All of them follow assigned clients like the website pages do. Resolving or muting issues stays in Bugsink.
