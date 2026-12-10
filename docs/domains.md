# Domains

The domains module shows staff and clients the domains a business looks after in Cloudflare: when each one expires, whether it renews by itself, its transfer lock and WHOIS privacy, and where its DNS points. Staff assign each domain to a client and choose what that client sees in the portal. Renewal reminders run automations and wake agents.

## Connecting Cloudflare

Domains reads through the tokens in Settings > Cloudflare; see [Cloudflare](cloudflare.md) for the permissions each needs. Domains uses Account Settings Read, Registrar Domains Read, Zone Read, Zone Settings Read, and DNS Read. A token that lacks one of the zone permissions still syncs, and the Domains settings page lists what it couldn't read. Connecting a token runs its first sync straight away.

## Syncing

Every connection syncs every six hours (`domains:sync`), and staff with the manage permission can sync from the Domains page or a token's card in Settings > Domains. A domain appears when it's registered with Cloudflare Registrar, has a Cloudflare zone, or both:

- **Registered with Cloudflare.** Dates, auto-renew, lock, and privacy come from Cloudflare Registrar.
- **Registered elsewhere, DNS on Cloudflare.** Tradehall shows the zone, nameservers, SSL mode, and DNS records. Cloudflare doesn't know the renewal date, so staff enter it on the domain's page, and reminders use it.

A domain that a sync no longer finds in its account, such as one transferred away, is marked missing rather than deleted. Remove it from its page once you're sure. Each sync shows on the monitoring page under Domain syncs, where a failed one can be retried; a sync only reads Cloudflare, so retrying is always safe.

### Excluding a domain

A connected account can hold domains you don't manage through Tradehall, such as your own product's domain. Choose **Exclude** on the domain's page to leave it out: syncs stop updating it, and it gets no renewal reminders, renewal billing, dashboard entry, client tab entry, or portal page. Excluded domains are listed only under the Domains page's Excluded view. Choose **Include again** to undo it, and the next sync brings the domain up to date.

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
| `domains_list` | Lists domains, filtered by client, expiring within a number of days, unassigned, or part of the name. Excluded domains are left out unless `excluded` is true. |
| `domains_get` | One domain by ID or name, with its DNS records |
| `domains_assign` | Assigns a domain to a client, or unassigns it |
| `domains_exclude` | Excludes a domain from syncs, reminders, billing, and the portal |
| `domains_include` | Includes an excluded domain again |
| `domains_sync` | Queues a sync of every connection |

## Permissions

| Permission | Allows |
| --- | --- |
| `domains.domains.view` | Seeing every domain, the Domains page, and the client tab |
| `domains.domains.manage` | Syncing, assigning domains, choosing what clients see, removing domains |

## What Cloudflare's API doesn't offer

Cloudflare's Registrar API (beta since April 2026) replaced the older domain endpoints, which stopped working on September 27, 2026. It returns each registration's status, dates, auto-renew, lock, and privacy, but not:

- **Registrant contacts.** No endpoint returns them, so the domain page has a Registrant field staff fill in.
- **Renewal prices or renewing.** Renewals aren't in the API yet, and Tradehall doesn't renew or change domains; it reads only.
- **Domains registered at other registrars.** Only their Cloudflare zone is visible, so their renewal dates are entered by hand.
- **Some extensions.** The beta covers a subset of the extensions Cloudflare Registrar sells. A domain whose extension isn't covered may be missing from the registrations list; its zone still syncs.
