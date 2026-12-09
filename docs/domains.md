# Domains

The domains module shows staff and clients the domains a business looks after in Cloudflare: when each one expires, whether it renews by itself, its transfer lock and WHOIS privacy, and where its DNS points. Staff assign each domain to a client and choose what that client sees in the portal. Renewal reminders run automations and wake agents.

## Connecting Cloudflare

An owner connects Cloudflare in Settings > Domains with an API token. Create one in the Cloudflare dashboard under My Profile › API Tokens (or Manage Account › API Tokens for an account-owned token) with these read-only permissions:

| Permission | What Tradehall reads |
| --- | --- |
| Account › Account Settings › Read | The accounts the token reaches and their names |
| Account › Registrar Domains › Read | Registrations: status, registration and expiry dates, auto-renew, transfer lock, WHOIS privacy |
| Zone › Zone › Read | Zones, their status, plan, and nameservers |
| Zone › Zone Settings › Read | The SSL/TLS encryption mode |
| Zone › DNS › Read | DNS records and DNSSEC |

Cloudflare only lists a token's accounts, or names one, when the token has Account Settings Read. Without it, Tradehall finds the accounts through the token's zones, and an account with registrations but no zones needs its account ID entered (the part after `dash.cloudflare.com/` in the dashboard's address). Account Settings Read is the simplest way to avoid that.

Limit the token to the accounts and zones you want synced. One token can reach several accounts, and you can connect as many tokens as you need, such as one for each Cloudflare account you manage. To sync only one account of a token that reaches several, enter its account ID.

Tradehall checks the token when you save it and runs the first sync straight away. If Cloudflare refuses it, the error says whether the token isn't accepted at all (mistyped, expired, or revoked) or which permission to add. The token is encrypted with `APP_KEY` and never shown again, sent to the browser, or shared with clients. If a token lacks one of the zone permissions, the sync still runs and lists what it couldn't read on the settings page.

## Syncing

Every connection syncs every six hours (`domains:sync`), and staff with the manage permission can sync from the Domains page or a connection's settings. A domain appears when it's registered with Cloudflare Registrar, has a Cloudflare zone, or both:

- **Registered with Cloudflare.** Dates, auto-renew, lock, and privacy come from Cloudflare Registrar.
- **Registered elsewhere, DNS on Cloudflare.** Tradehall shows the zone, nameservers, SSL mode, and DNS records. Cloudflare doesn't know the renewal date, so staff enter it on the domain's page, and reminders use it.

A domain that a sync no longer finds in its account, such as one transferred away, is marked missing rather than deleted. Remove it from its page once you're sure. Each sync shows on the monitoring page under Domain syncs, where a failed one can be retried; a sync only reads Cloudflare, so retrying is always safe.

## Assigning domains and the portal

On a domain's page, staff pick its client, whether the client sees it in the portal, and which sections they see:

| Section | Shows |
| --- | --- |
| Registration | Renewal date, whether it auto-renews, status, registration date, registrant |
| Security | Transfer lock, WHOIS privacy, SSL mode, DNSSEC |
| Nameservers | The domain's nameservers |
| DNS records | Record types, names, and values. TXT values stay hidden, since they often hold verification codes and keys. |

Settings > Domains sets the sections a newly found domain starts with. Clients never see the Cloudflare account, staff notes, or the token. The portal's Domains entry only appears for contacts whose client has a visible domain. A client's Domains tab lists its domains for staff.

Custom fields work on domains as on other records (see [Custom fields](custom-fields.md)), and fields marked visible to clients show on the portal page.

## Renewal reminders and automations

`domains:remind` runs daily at 07:00. For each domain with a known expiry date, it fires once for every reminder threshold the date crosses (60, 30, 14, 7, and 1 days by default; change them in Settings > Domains), and once when it expires. A domain first found with 5 days left fires the 7 day reminder, not every larger one. A renewal moves the expiry date, which starts the reminders over.

Catalog events, for automations:

| Event | When |
| --- | --- |
| `domains.domain_expiring` | A reminder threshold is crossed. Carries `days_left` and `threshold`. |
| `domains.domain_expired` | The expiry date passed. |
| `domains.domain_changed` | A sync saw the registrar, status, expiry date, auto-renew, lock, nameservers, or zone status change. Carries `changes` with each field's `from` and `to`. |
| `domains.domain_renewed` | The expiry date moved forward. Carries `years`, `amount`, `billed`, and `skipped`. |
| `domains.domain_found` | A sync found a new domain. |
| `domains.domain_assigned` | Staff assigned a domain to a client or moved it. |

Agents can listen for the `domains.domain_expiring` signal, which only fires for domains that won't renew by themselves (auto-renew off, or registered elsewhere), and `domains.domain_expired`. The dashboard lists domains expiring in the next 60 days and flags the ones that won't renew by themselves.

## Billing renewals

Turn on **Bill clients when a domain renews** in Settings > Domains to send renewals to invoicing. When a sync sees a domain's expiry date move forward (or staff move a date forward on a domain registered elsewhere), Tradehall records the renewal once for that new date and, if the domain has a client, adds a line to the client's unbilled work, which their next invoice picks up. The line is the years added (rounded, at least one) times a yearly price:

1. The domain's own **Price a year**, if set.
2. Otherwise its **Cost a year** (what the registrar charges) plus the markup percent from settings.
3. Otherwise the default price a year from settings.

Nothing is billed when billing is off, the domain is unticked for billing (for example, the client pays the registrar directly), it has no client, or the price is zero. The domain page lists each renewal and whether it was billed, and every renewal fires `domains.domain_renewed`. Cloudflare's API has no prices, so they are entered in Tradehall.

## Tools for agents and MCP clients

| Tool | Does |
| --- | --- |
| `domains_list` | Lists domains, filtered by client, expiring within a number of days, unassigned, or part of the name |
| `domains_get` | One domain by ID or name, with its DNS records |
| `domains_assign` | Assigns a domain to a client, or unassigns it |
| `domains_sync` | Queues a sync of every connection |

## Permissions

| Permission | Allows |
| --- | --- |
| `domains.domains.view` | Seeing every domain, the Domains page, and the client tab |
| `domains.domains.manage` | Connecting Cloudflare, syncing, assigning domains, choosing what clients see, removing domains |

## What Cloudflare's API doesn't offer

Cloudflare's Registrar API (beta since April 2026) replaced the older domain endpoints, which stopped working on September 27, 2026. It returns each registration's status, dates, auto-renew, lock, and privacy, but not:

- **Registrant contacts.** No endpoint returns them, so the domain page has a Registrant field staff fill in.
- **Renewal prices or renewing.** Renewals aren't in the API yet, and Tradehall doesn't renew or change domains; it reads only.
- **Domains registered at other registrars.** Only their Cloudflare zone is visible, so their renewal dates are entered by hand.
- **Some extensions.** The beta covers a subset of the extensions Cloudflare Registrar sells. A domain whose extension isn't covered may be missing from the registrations list; its zone still syncs.
