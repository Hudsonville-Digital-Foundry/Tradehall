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

## In the portal

Client contacts see **Websites** in the portal when their client has a site marked **Show it in the client's portal**. They see each site's address, whether it's up, its uptime over the last 30 days, and when its certificate renews. Staff notes, the host, and the admin and repository links stay private. Hide the portal entry for some contacts under Settings > Portal access (`websites.portal.websites`).

## Permissions

| Permission | Allows |
| --- | --- |
| `websites.websites.view` | Seeing websites, their checks, and outages |
| `websites.websites.manage` | Adding, changing, checking, and removing websites, and getting their alert emails |

Both can be limited to assigned clients under Settings > Roles.

## Automations, agents, and MCP

Automations can run when a site is added (`websites.website_added`), goes down (`websites.website_down`, with the reason), comes back (`websites.website_up`, with `downtime_minutes`), or has a certificate expiring (`websites.certificate_expiring`, with `days_left` and `threshold`). Agents can act on the `websites.website_down` and `websites.certificate_expiring` signals, for example to open a ticket or draft a note to the client.

Agents and MCP clients get `websites_list`, `websites_get`, `websites_create`, `websites_update`, and `websites_check`, checked against the same permissions and assigned clients as the pages. Removing a site stays in the UI.
