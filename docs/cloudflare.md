# Cloudflare

The Cloudflare module keeps the read-only Cloudflare API tokens that other modules read through. Domains reads registrations, zones, and DNS with them, and Websites shows each site's traffic and speed from them. Tradehall never changes anything in Cloudflare.

## Connecting a token

Manage tokens in Settings > Cloudflare, which the Cloudflare card on Settings > Integrations links to. Create a token in the Cloudflare dashboard under My Profile › API Tokens (or Manage Account › API Tokens for an account-owned token) with the read-only permissions you want Tradehall to use:

| Permission | What Tradehall reads |
| --- | --- |
| Account › Account Settings › Read | The accounts the token reaches and their names |
| Account › Registrar Domains › Read | Domains: registrations, expiry, auto-renew, lock, privacy |
| Account › Account Analytics › Read | Websites: visitors, page views, and Core Web Vitals from Web Analytics |
| Zone › Zone › Read | Domains and Websites: zones and nameservers |
| Zone › Zone Settings › Read | Domains: the SSL/TLS encryption mode |
| Zone › DNS › Read | Domains: DNS records and DNSSEC |
| Zone › Analytics › Read | Websites: requests, visits, bandwidth, cache, and errors |

Cloudflare only lists a token's accounts, or names one, when the token has Account Settings Read. Without it, Tradehall finds the accounts through the token's zones, and an account with registrations but no zones needs its account ID entered (the part after `dash.cloudflare.com/` in the dashboard's address).

Connect as many tokens as you need, such as one for your own Cloudflare login and one for a client's. Tradehall checks each token when you save it, and again every morning (`cloudflare:check`, 05:40) or when you press **Check tokens**. The settings page and the integration card list what each token can't read. Tokens are encrypted with `APP_KEY` and never shown again, sent to the browser, or shared with clients.

Connecting a token starts a domain sync and reads the last week of traffic for every website straight away.

## Website traffic

For each website, Tradehall finds the Cloudflare zone that serves its address (`www.example.com` is served by the `example.com` zone) in any connected token, and reads one row per day:

- From the zone's HTTP analytics (every plan): requests, visits, bandwidth, requests served from cache, and 4xx and 5xx responses, for visitors' requests to that hostname only.
- From Web Analytics, when the site has it turned on: page views, visits, and the 75th percentile Largest Contentful Paint, Interaction to Next Paint, and Cumulative Layout Shift.

`cloudflare:traffic` queues a read of the last two days for every website nightly at 04:10, since Cloudflare can still be filling in the day before yesterday. Days are UTC and end yesterday.

A website's page shows a Traffic panel for the last seven days: visitors (Web Analytics' visits when the site has it, since the zone's count includes bots), page views, a speed rating from LCP (fast up to 2.5s, moderate up to 4s, slow beyond), requests, bandwidth, the share served from cache, the share of server errors, and INP and CLS against Google's thresholds. Changes are against the week before. If no token reaches the site's zone, or the token can't read its analytics, the panel says what to add.

The client's portal shows only visitors, page views, and the speed rating, and only once there's data.

## Tools for AI agents and MCP clients

| Tool | Does |
| --- | --- |
| `cloudflare_list_connections` | Lists the tokens, the accounts each reaches, and what each can't read (never the token) |
| `cloudflare_get_traffic` | A website's daily traffic and totals for up to 30 days |
| `cloudflare_sync_traffic` | Reads a website's traffic now instead of waiting for the night |

`websites_get` also returns the Traffic panel. Connecting, changing, and removing tokens stays with a person in Settings > Cloudflare.

## Permissions

| Permission | Allows |
| --- | --- |
| `cloudflare.connections.manage` | Connecting, changing, checking, and removing tokens |

Traffic follows the website's own permissions and assigned-client scopes: anyone who can see a website sees its panel, and reading traffic now needs `websites.websites.manage`. When the tokens moved here from Domains, roles that could manage domains were given this permission too.
