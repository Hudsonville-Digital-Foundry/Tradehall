# Websites

The websites module keeps the sites you build and look after for clients. For each site it records where the site is hosted, what it's built with, and links to its admin and repository. Every five minutes it checks that each site answers and reads its TLS certificate. Staff get an email when a site goes down, when it comes back, and when a certificate is close to expiring. Clients see their sites, whether each is up, and its uptime in the portal.

## Adding a website

Choose **New website** on the Websites page or on a client's Websites tab, then fill in:

- **Client** and **Name**, such as "Main website" or "Online store".
- **Address**: the page to check. `example.com` becomes `https://example.com`.
- **Hosted on** and **Built with**, such as "Cloudflare Pages" and "Astro", or "WP Engine" and "WordPress".
- **Repository** and **Admin or dashboard link**, so the next person can find them.
- **Notes**, for staff only. Keep logins in your password manager. Tradehall doesn't store passwords.

Agents and MCP clients add sites with `websites_create`.

## Checks

`websites:check` runs every five minutes and checks every site that has **Check it every five minutes** on, eight at a time. A check fails when the site:

- can't be reached or takes more than 15 seconds to answer,
- answers with an HTTP 4xx or 5xx status, or
- doesn't contain the **Text the page must contain**, when you set one. Use this to catch a page that answers but shows an error, such as "Error establishing a database connection" on a broken WordPress site.

Checks only reach addresses on the public internet. A site whose name points at this server, a private network, or a cloud metadata address fails with "Tradehall only checks websites on the public internet." Calendar feeds, MCP client documents, and automation requests follow the same rule.

A site is **down** after two failed checks in a row, so one dropped request doesn't wake anyone. Tradehall then records an outage, emails staff, and adds an entry to the client's activity. When a check passes again, the outage closes and staff get a "back up" email that says how long the site was down. A site that stays down doesn't send more email.

**Check now** on a site's page, or `websites_check`, runs a check immediately.

Alerts go to every active staff member whose role lets them manage that site (`websites.websites.manage`). A role limited to assigned clients only hears about its own clients' sites.

### Certificates

For `https://` addresses each check also reads the certificate the site serves. The site page shows when it expires, who issued it, and whether a browser would accept it. A certificate for the wrong name, from an untrusted issuer, or past its expiry shows the problem in red.

Staff get one reminder when a certificate has 14, 7, and 1 days left, and one more if it expires. Most hosts renew certificates by themselves, so a reminder usually means renewal is failing. A renewed certificate starts the reminders over.

### Uptime

Uptime is the share of the last 30 days the site wasn't in an outage, counted from when the site was added. It shows on the Websites list, the site page, the client's tab, and the portal. Each site page lists its last 20 outages, how long each lasted, and why.

Turning checks off closes any open outage and marks the site **Checks off**. Turning them back on starts it over as **Not checked yet**.

## Traffic

When a connected Cloudflare token reaches the zone that serves a website, its page shows a Traffic panel for the last seven days: visitors, page views, a speed rating, requests, bandwidth, cache, and server errors, read nightly. Clients see visitors, page views, and speed in the portal. See [Cloudflare](cloudflare.md).

## Care plans

Sell care plans as [agreement plans](agreements.md), such as "Website care, $150 flat, 1 hour included", and start an agreement for each web client. The agreement bills every month through invoicing with any time you logged past the included hours.

## Change requests

Clients ask for changes to their sites under **Website changes** in the portal: which site, what they want, and the details. Staff can also take one down for them from a website's page (**Request a change**) or under Services > Website changes. Staff who can work on change requests for that client get an email.

Each request then goes one of two ways:

- **Plan hours.** For a small change. Pick **Start on plan hours**, with an estimate the client sees. Time you log on the request goes on the client's timesheet, so their [agreement's](agreements.md) included hours cover it first and the rest bills at the hourly rate on the next monthly invoice. The request's page shows each agreement's hours used and left this month.
- **Quote.** For a bigger change. **Send a quote** prefills a line with the title, the estimate, and the hourly rate; change it as you like. Invoicing emails the quote. When the client accepts it, its invoice is issued and the request moves to in progress; when they decline, it shows **Quote declined**, and you can quote again, move it to plan hours, or cancel it. Time logged on a quoted request is kept on the request for the record and never billed again.

When the work is ready, **Share a preview** with a link to a staging site or preview deployment. The client gets an email and, in the portal, either approves it or tells you what to change, which sends it back to in progress. You can share a new link as often as you need. Only an approved request can be marked live, and marking it live emails the client.

Every step, comment, preview link, and approval stays in the request's history. Comments reach the client by email unless you tick **Internal note**; internal notes and time on quoted work stay with staff. A client can cancel a request until work starts; staff can cancel it any time before it goes live, which withdraws an unanswered quote.

The dashboard lists requests waiting on you (new, approved, or with a declined quote), and the sidebar entry counts new and approved ones.

## In the portal

Client contacts see **Websites** in the portal when their client has a site marked **Show it in the client's portal**. They see each site's address, whether it's up, its uptime over the last 30 days, and when its certificate renews. Staff notes, the host, and the admin and repository links stay private. Hide the portal entry for some contacts under Settings > Portal access (`websites.portal.websites`). Asking for changes and approving previews is its own portal area (`websites.portal.changes`).

## Permissions

| Permission | Allows |
| --- | --- |
| `websites.websites.view` | Seeing websites, their checks, and outages |
| `websites.websites.manage` | Adding, changing, checking, and removing websites, and getting their alert emails |
| `websites.changes.manage` | Working on change requests (plan hours, previews, marking live, comments, cancelling) and getting their emails. Quoting also needs `invoicing.invoices.manage`, and logging plan hours `timesheets.time.log` |

Seeing change requests needs `websites.websites.view`. All of them can be limited to assigned clients under Settings > Roles.

## Automations, agents, and MCP

Automations can run when a site is added (`websites.website_added`), goes down (`websites.website_down`, with the reason), comes back (`websites.website_up`, with `downtime_minutes`), or has a certificate expiring (`websites.certificate_expiring`, with `days_left` and `threshold`). Agents can act on the `websites.website_down` and `websites.certificate_expiring` signals, for example to open a ticket or draft a note to the client.

Change requests publish `websites.change_requested`, `websites.change_quoted`, `websites.change_started`, `websites.preview_shared`, `websites.change_approved`, `websites.revisions_requested`, `websites.change_published`, `websites.change_commented`, and `websites.change_cancelled`. Agents can act on the `websites.change_requested`, `websites.change_approved`, and `websites.revisions_requested` signals, which fire only for what a client did.

Agents and MCP clients get `websites_list`, `websites_get`, `websites_create`, `websites_update`, and `websites_check`, and for change requests `websites_list_changes`, `websites_get_change`, `websites_request_change`, `websites_plan_change`, `websites_quote_change`, `websites_log_change_time`, `websites_share_preview`, `websites_publish_change`, `websites_comment_change`, and `websites_cancel_change`, checked against the same permissions and assigned clients as the pages. Removing a site stays in the UI. Approving a preview is the client's alone, so no tool does it.
