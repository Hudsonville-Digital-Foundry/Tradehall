# 1Password

The 1Password module keeps the 1Password accounts you pay for on your clients' behalf: how many seats you pay 1Password for, what a seat costs you, and which agreement bills the client for them. A change in seats updates the client's agreement from its next bill, so the seats you pay for and the seats you bill stay in step. For Business and Enterprise accounts, Tradehall reads who has access every morning through the 1Password Users API, read-only.

It sits beside [Microsoft 365](microsoft-365.md) and [Google Workspace](google-workspace.md).

## Accounts

Add an account from 1Password in the sidebar, a client's 1Password tab, or Ctrl+K. Each account has:

- **Name**, **plan** (Teams, Business, or Enterprise), and the **sign-in address**, such as `creekside.1password.com`.
- **Seats you pay for**, **your cost per seat** a month, how often 1Password bills you, and the renewal date.
- **Notes** for staff, rendered as Markdown. Keep admin passwords and recovery codes in 1Password itself.
- The **connection** that lets Tradehall read the account (see below).

The account page shows what the seats cost you a month and, when an agreement add-on bills them, what the client pays a month for them.

### Billing seats on an agreement

An account's seats can set what one of the client's current agreements bills: its user count, for a per-user agreement, or the quantity of one of its add-ons, such as a "1Password Business" line at your resale price. Saving the account changes the agreement to match the seats from the agreement's next bill; months already billed stay as they were. The account flags it when the agreement and the seats differ. Only people who can manage agreements for that client can tie an account to one. Removing an account, or moving it to another client, leaves the agreement billing what it did.

## Connecting an account

The Users API comes with 1Password Business and Enterprise, not Teams. A Teams account keeps working here with seats entered by hand.

1. Sign in to the client's account in a browser as an owner or administrator. The account ID is the 26 characters in the address after `/app#/`, such as `WX52YXL2MVEPBK43P3R4XMWKXI`.
2. Go to **Integrations › Directory › OAuth Application**, pick **Client credentials**, and give it only the **View users** scope. Tradehall never suspends or reactivates anyone.
3. Copy the client ID and client secret into the account's **Connection** section, with the account's region. 1Password shows the secret once. Tradehall encrypts it with `APP_KEY` and never shows it again, on the page or through AI tools.
4. Press **Check connection** on the account's page.

Each sync asks 1Password for a 15-minute token with those credentials. The Users API doesn't work with accounts that use automated provisioning from an identity provider.

To rotate the secret, rotate it on the OAuth application in 1Password (the old one keeps working for 6 hours) and paste the new one. Leaving the field blank keeps the saved secret.

## What a sync does

`onepassword:sync` runs every morning at 06:35 for every connected Business or Enterprise account. **Sync now** on an account runs it at once.

- It lists the account's active and suspended users and keeps them on the account's page. People who haven't accepted their invitation yet aren't listed, because the API leaves them out.
- It counts active users as seats in use. Paid seats nobody uses show as unused on the account, the list, and the dashboard. More active users than paid seats is flagged too.
- With **Let syncs set seats to the active users** on, each sync sets the seats to the active count, and any agreement they bill follows. That suits a monthly plan, which 1Password bills by the people in the account. Leave it off for an annual plan with a set seat count.
- A failed sync keeps the reason on the account and on the dashboard. Nothing is written to 1Password.

The API doesn't say which users are guests, so the active count includes them. If a client uses guests, check the seat count against the billing page in 1Password before turning on seats following active users.

## Events and AI tools

The module publishes `onepassword.account_added` and `onepassword.seats_changed` for [automations](automations.md).

Agents and MCP clients get `onepassword_list`, `onepassword_get`, `onepassword_create`, `onepassword_update`, `onepassword_sync`, and `onepassword_list_users`. Tools never take or show the client secret, which is pasted on the account's page. Removing an account stays with a person.

## Permissions

`onepassword.accounts.view` sees accounts, seats, and users; `onepassword.accounts.manage` adds, changes, syncs, and removes them. Both can be limited to assigned clients.
