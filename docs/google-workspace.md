# Google Workspace

The Google Workspace module keeps the Workspace accounts you manage for clients: the licenses each client pays Google for, how many are in use, and when an annual plan renews. A subscription's seats can set what the client's agreement bills, so a license change and the bill stay in step. Through one Google Cloud service account, Tradehall reads each account's users, licenses, and 2-Step Verification every morning, read-only. Clients see their licenses in the portal.

It sits beside [Microsoft 365](microsoft-365.md); use whichever each client is on.

## Accounts

Add an account from Google Workspace in the sidebar, a client's Google Workspace tab, or Ctrl+K. Each account has:

- **Name** and **primary domain**, such as `craftcoffee.com`.
- **Admin to act as**: a super admin of the account, such as your own admin login there. The sync reads the account as this person, so it sees what they see. Leave it empty until you set up delegation.
- **Notes** for staff, rendered as Markdown. Keep passwords in your password manager; Tradehall has no place for them.
- Whether its licenses show in the client's portal.
- Whether syncs set seats to what's assigned (see [What a sync does](#what-a-sync-does)).

## Subscriptions

On an account's page, **Add subscription** records a license: the product (such as Google Workspace Business Standard), Google's SKU ID (such as `1010020028`), seats paid for, seats in use, the plan, the renewal date, whether it renews by itself, and your monthly cost per seat. Seats paid for but not in use show as unused on the account, the list, and the dashboard.

Google sells two plans:

- **Flexible** bills each month for the licenses assigned, with no commitment.
- **Annual** commits to a seat count for a year. Seats can be added at any time but only lowered at renewal.

### Billing seats on an agreement

A subscription can set what one of the client's current agreements bills: its user count, for a per-user agreement, or the quantity of one of its add-ons. Saving the subscription changes the agreement to match the seats from the agreement's next bill; months already billed stay as they were. Each subscription shows what its agreement bills and flags it when they differ. Only people who can manage agreements for that client can tie a subscription to one. Removing a subscription, or moving its account to another client, leaves the agreement billing what it did.

## Reminders

`workspace:remind` runs daily at 07:15. An annual subscription with a renewal date fires `workspace.renewal_due` 30, 7, and 1 days before it renews, since renewal is the only time its seats can go down. Each reminder fires once; changing the date starts them over. It also wakes agents through a signal, and automations can act on it. Flexible subscriptions get no reminders. The dashboard lists renewals in the next 30 days.

## In the portal

Contacts whose client has a visible account get a Google Workspace page with each license, how many seats are in use, its plan, and when it renews. Costs, agreements, the admin, and notes stay private. The portal permission key is `workspace.portal.customers`.

## Permissions

| Permission | Allows |
| --- | --- |
| `workspace.customers.view` | Seeing accounts and subscriptions, the client tab, and the dashboard widget |
| `workspace.customers.manage` | Adding, changing, and removing accounts and subscriptions, and syncing |

Both can be limited to assigned clients. Tying seats to an agreement also needs `agreements.agreements.manage` for the client.

## Syncing from Google

Tradehall reads each account through a service account with domain-wide delegation: one service account in your own Google Cloud project, which each client's Admin console allows to read it. You aren't a Google reseller for this to work, and nothing is installed in the client's account. Tradehall only reads: it never changes licenses, users, or settings.

### Set up the service account once

1. In the [Google Cloud console](https://console.cloud.google.com/), create a project, such as "Tradehall".
2. Under APIs & Services > Library, enable the **Admin SDK API** and the **Enterprise License Manager API**.
3. Under IAM & Admin > Service accounts, create a service account. It needs no roles in the project.
4. On the service account's Keys tab, choose Add key > Create new key > JSON. Google downloads a key file. If Google refuses because key creation is disabled, your Google Cloud organization enforces the `iam.managed.disableServiceAccountKeyCreation` policy (new organizations have had it on by default since 2024); turn it off for this project under IAM & Admin > Organization policies, or create the project outside the organization.
5. In Tradehall, open Settings > Integrations > Google Workspace and paste the whole key file. Tradehall checks it with Google before saving and keeps the private key encrypted. The card then shows the service account's **client ID** and the **OAuth scopes** each client needs to allow.

Treat the key file like a password: delete the downloaded copy once it's saved in Tradehall, and if it leaks, delete the key in Google Cloud and paste a new one.

### Connect each account

1. Sign in to the client's [Admin console](https://admin.google.com/) as a super admin.
2. Go to Security > Access and data control > API controls > **Manage Domain Wide Delegation**, and choose **Add new**.
3. Enter the client ID and the scopes from the account's page in Tradehall (both have a copy button):
   - `https://www.googleapis.com/auth/admin.directory.user.readonly` for users, suspensions, admins, and 2-Step Verification
   - `https://www.googleapis.com/auth/apps.licensing` for which license each user holds. Google has no read-only scope for License Manager; Tradehall only reads through it.
4. In Tradehall, edit the account and enter a super admin's address under **Admin to act as**, then press **Check connection**. Google can take a few minutes to apply new delegation.

To stop Tradehall reading an account, delete its entry under Domain Wide Delegation, or clear the admin in Tradehall.

### What a sync does

`workspace:sync` runs daily at 06:25 for every account with an admin named, and **Sync now** on an account runs it at once.

- **Licenses.** Tradehall counts the Workspace licenses assigned for each SKU and puts that count in the matching subscription's seats in use. A SKU with no matching subscription is added, billing nothing, so you can tie it to an agreement afterwards. Google doesn't share how many seats an annual plan committed to without the Reseller API, so the seats you pay for stay what you enter.
- **Seats follow what's assigned.** With this option on an account, seats also follow the assigned count, and a subscription billing an agreement changes the agreement with it. That matches how a Flexible plan bills. It is off by default.
- **Users.** Everyone in the account, with their licenses, whether they're suspended or archived, whether they're an admin, and when they last signed in. The account's page lists licensed people without 2-Step Verification and suspended or archived people who still hold a license.
- **2-Step Verification.** Whether each person has set it up, and whether the account's policy requires it of them. The page counts active people it isn't required of; require it under Security > Authentication > 2-step verification so no one can turn it off. Unlike Microsoft's MFA report, this needs no premium license.

A failed sync keeps the last good data and shows Google's error on the account and the dashboard. When delegation is missing, the error says what to add and where.

## Automations, agents, and MCP

Catalog events: `workspace.customer_added`, `workspace.seats_changed` (with `seats_before`), `workspace.renewal_due`. Signal: `workspace.renewal_due`.

| Tool | Does |
| --- | --- |
| `workspace_list` | Accounts with subscriptions, seat totals, unused seats, sync state, and billing mismatches |
| `workspace_get` | One account with its notes and subscriptions |
| `workspace_create` | Adds an account |
| `workspace_update` | Changes an account, or moves it to another client |
| `workspace_add_subscription` | Adds a subscription, optionally billing an agreement |
| `workspace_update_subscription` | Changes seats, plan, renewal, or billing |
| `workspace_sync` | Syncs an account from Google now |
| `workspace_list_users` | An account's synced users with licenses and 2-Step Verification, optionally only those without it |

Removing accounts and subscriptions stays with a person.
