# Microsoft 365

The Microsoft 365 module keeps the tenants you manage for clients: how you reach each one, the license subscriptions the client pays for, and when they renew. A subscription's seats can set what the client's agreement bills, so a license change and the bill stay in step. Clients see their licenses in the portal.

## Tenants

Add a tenant from Microsoft 365 in the sidebar, a client's Microsoft 365 tab, or Ctrl+K. Each tenant has:

- **Name** and **default domain**, such as `contoso.onmicrosoft.com`, and optionally the **tenant ID** (the directory ID from Entra), which the Microsoft sync fills in when the client consents.
- **How you reach it**: a GDAP relationship, an admin account the client gave you, or none. For GDAP, enter the date the relationship ends. GDAP relationships last at most two years, and when one ends you lose admin access until the client approves a new one.
- **Notes** for staff, rendered as Markdown. Keep passwords in your password manager; Tradehall has no place for them.
- Whether its licenses show in the client's portal.

## Subscriptions

On a tenant's page, **Add subscription** records a license: the product (such as Microsoft 365 Business Premium), Microsoft's SKU, seats paid for, seats in use, the term (monthly, annual, or three years), the renewal date, whether it renews by itself, and your monthly cost per seat. Seats paid for but not in use show as unused on the tenant, the list, and the dashboard.

### Billing seats on an agreement

A subscription can set what one of the client's current agreements bills:

- **Its user count**, for a per-user agreement, such as a managed services plan priced per user.
- **One of its add-ons**, such as an "Exchange Online" line priced per license.

Saving the subscription changes the agreement to match the seats, from the agreement's next bill; months already billed stay as they were. Each subscription shows what its agreement bills and flags it when they differ, for example after someone edits the agreement by hand. Only people who can manage agreements for that client can tie a subscription to one. Removing a subscription, or moving its tenant to another client, leaves the agreement billing what it did.

## Reminders

`m365:remind` runs daily at 07:10:

- **Renewals.** An annual or three-year subscription with a renewal date fires `m365.renewal_due` 30, 7, and 1 days before it renews. Under Microsoft's new commerce terms, seats on those terms can only be lowered at renewal, so these are the chances to do it. Monthly subscriptions get no reminders.
- **GDAP.** A tenant reached through GDAP fires `m365.gdap_expiring` 30, 7, and 1 days before the relationship ends, and once when it has ended.

Each reminder fires once; changing the date starts them over. Both also wake agents through signals, and automations can act on them. The dashboard lists renewals and GDAP end dates in the next 30 days and subscriptions whose seats don't match their agreement.

## In the portal

Contacts whose client has a visible tenant get a Microsoft 365 page with each license, how many seats are in use, its term, and when it renews. Costs, agreements, admin access, and notes stay private. The portal permission key is `m365.portal.tenants`.

## Permissions

| Permission | Allows |
| --- | --- |
| `m365.tenants.view` | Seeing tenants and subscriptions, the client tab, and the dashboard widget |
| `m365.tenants.manage` | Adding, changing, and removing tenants and subscriptions |

Both can be limited to assigned clients. Connecting a tenant to Microsoft and syncing it need `m365.tenants.manage`. Tying seats to an agreement also needs `agreements.agreements.manage` for the client.

## Syncing from Microsoft

Tradehall can read each tenant through Microsoft Graph, so seats in use, users, and MFA fill in on their own. It only reads: it never changes licenses, users, or settings in a tenant.

### Set up the app once

1. In the Entra admin center of your own tenant, go to App registrations and register a new app. Pick **Accounts in any organizational directory (multitenant)**.
2. Under Authentication, add a **Web** redirect URI. Settings > Integrations > Microsoft 365 shows the exact address; it is your Tradehall address followed by `/m365/consent`.
3. Under API permissions, add these Microsoft Graph **application** permissions:
   - `LicenseAssignment.Read.All` for licenses and seats
   - `User.Read.All` for users and their licenses
   - `AuditLog.Read.All` for MFA registration
4. Under Certificates & secrets, make a client secret. Note when it expires; Tradehall's sync fails once it does.
5. In Tradehall, open Settings > Integrations > Microsoft 365 and enter the application (client) ID, your tenant's ID or default domain, and the secret. Tradehall checks them with Microsoft before saving and keeps the secret encrypted.

### Connect each tenant

On a tenant's page, **Connect tenant** sends you to Microsoft's admin consent page for that tenant. Someone with rights to approve apps there accepts: a client's Global Administrator, or you through GDAP if your relationship includes the Privileged Role Administrator or Cloud Application Administrator role. When you approve it yourself, Microsoft brings you back to the tenant, and Tradehall saves its directory ID and syncs right away. You can also copy the link and send it to the client's admin; once they approve, press **Check connection**, and Tradehall finds the consent and saves the directory ID from Microsoft's answer.

### What a sync does

`m365:sync` runs daily at 06:20 for every connected tenant, and **Sync now** on a tenant runs it at once.

- **Licenses.** Each paid license Microsoft reports updates the subscription with the same SKU: seats in use, and what Microsoft says was bought (shown under the seats as "Microsoft says N"). A license with no matching subscription is added, billing nothing, so you can tie it to an agreement afterwards. Free and trial-sized licenses (10,000 seats or more) and non-user licenses are skipped.
- **Seats follow Microsoft.** With this option on a tenant, the paid seat count also follows Microsoft, and a subscription billing an agreement changes the agreement with it. It is off by default, so a mistaken purchase in Microsoft doesn't reach the bill until you look.
- **Users.** Members (guests are skipped) with their licenses and whether the account is enabled. The tenant page lists licensed users without MFA and disabled users who still hold a license.
- **MFA.** Read from Entra's registration report, which needs Entra ID P1 or better in the client's tenant (Business Premium includes it). Without it, licenses and users still sync and MFA shows as unknown.

A failed sync keeps the last good data and shows Microsoft's error on the tenant and the dashboard. The dashboard also counts licensed users without MFA.

## Automations, agents, and MCP

Catalog events: `m365.tenant_added`, `m365.seats_changed` (with `seats_before`), `m365.renewal_due`, `m365.gdap_expiring`. Signals: `m365.renewal_due`, `m365.gdap_expiring`.

| Tool | Does |
| --- | --- |
| `m365_list` | Tenants with subscriptions, seat totals, unused seats, and billing mismatches |
| `m365_get` | One tenant with its notes and subscriptions |
| `m365_create` | Adds a tenant |
| `m365_update` | Changes a tenant, or moves it to another client |
| `m365_add_subscription` | Adds a subscription, optionally billing an agreement |
| `m365_update_subscription` | Changes seats, terms, or billing |
| `m365_sync` | Syncs a connected tenant from Microsoft now |
| `m365_list_users` | A tenant's synced users with licenses and MFA, optionally only those without MFA |

Removing tenants and subscriptions, and approving a tenant's consent, stay with a person.
