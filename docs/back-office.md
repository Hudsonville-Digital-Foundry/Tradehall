# Back office

The Back office module keeps your own business's books: the vendors you have accounts with, what you pay each month or year, the renewals coming up, and how your costs compare with your recurring revenue, today and over the next 24 months. Open it from **Back office** in the sidebar, under Admin.

It never holds passwords or recovery codes. Keep those in your password manager.

## Accounts

An account is a vendor your business signs in to, such as your host, registrar, email service, or phone provider. Each has:

- **Name** and **Sign in at**, the address you sign in to.
- **Login**, the email or username it uses.
- **Two-factor**, where its second factor lives, such as 1Password or a YubiKey.
- **Paid with**, such as "Business card ending 4242".
- **Notes**, which render as Markdown.

An account's page lists its costs and what its running ones come to a month. Removing an account keeps its costs, without an account.

## Costs

A cost is one thing you pay for: a server, a subscription, a domain, insurance, a one-time buy. Each has:

- **Name**, **account**, and **category**: hosting, software, domains, email, phone, AI, hardware, insurance, legal and filings, fees, marketing, office, or other.
- **Amount** and how often it's **charged**: monthly, yearly, or one time. A yearly cost gives the yearly amount.
- **Status**:
  - **Running**: paid now.
  - **Proposed**: suggested, not decided yet.
  - **Planned**: decided, not started yet.
  - **Deferred**: put off.
  - **Cut**: cancelled or decided against.

  Deferred and cut costs stay on record but count nowhere. Set a cancelled cost to Cut rather than removing it, so you can see what you stopped paying for.
- **Who it's for**: **overhead** is your own; **pass-through** is paid for a client and billed back, and names the client.
- **Starts**, for a cost that hasn't started yet, and the **next charge**: the renewal date of a yearly cost, the date of a one-time cost, or the billing day of a monthly one.

## The budget page

- **Monthly costs**: what running costs come to in an average month, with yearly costs spread over twelve, split into overhead and pass-through.
- **With proposed and planned**: the same, adding proposed and planned costs.
- **Recurring revenue**: active recurring invoices plus active agreements, as the person looking may see them.
- **Net each month**: recurring revenue less running costs.
- **Revenue goal**: recurring revenue as a share of the monthly goal set in Settings > Back office (3,000 until you change it; leave it empty to hide it).
- **Costs by month**: a cash-basis forecast for the next 24 months. A yearly cost lands in its renewal month, a one-time cost in its month, and a cost with a start date from that month on. Revenue stays at today's level. Show as a table lists the same numbers.
- **Coming up**: yearly renewals and one-time charges in the next 60 days.
- **Running costs by category**.

The dashboard shows monthly costs against recurring revenue, and the renewals in the next 30 days.

## Your own equipment and domains

Your business's equipment and domains live in [Assets](assets.md) and [Domains](domains.md) like any client's. Add your business as a client, then pick it under **Settings > Back office**. The budget page then links to its equipment and domains.

## Importing a spreadsheet

**Import** takes a CSV file, or rows pasted in. The first row names the columns. **Name** and **Amount** are required. Tradehall also reads Account (or Vendor), Category, Cadence (or Billing, Frequency), Status, Type (overhead or pass-through), Client, Starts, Next charge (or Renews), and Notes.

- **Amounts** can be written as 18, 18.00, or $1,200.
- **Cadence** reads monthly, mo, yearly, annual, one-time, and the like.
- **Dates** can be written as 2027-03-31, 3/31/2027, or 2027-03.
- **Matching.** A row whose account and name match a cost you already have (ignoring case) updates it, filling only the columns the row has. Other rows add costs. Accounts are matched by name and added when new. Clients are matched by name.
- **All or nothing.** If any row is wrong, nothing is imported and every problem is listed by row number.

One import takes up to 1,000 rows.

## Linking a bank

The **Bank** tab reads a bank or card account through [Stripe Financial Connections](https://stripe.com/financial-connections), so the budget can be checked against what actually left the account. You sign in to your bank in Stripe's window; Tradehall never sees that sign-in and only reads balances and transactions.

Before the first link:

1. Connect Stripe in Settings > Integrations (or set `STRIPE_SECRET`). A restricted key needs access to Financial Connections, Customers, Balance, and Payouts.
2. Paste your Stripe **publishable key** in Settings > Back office. It starts with `pk_live_` or `pk_test_`, must be in the same mode as the secret key, and isn't a secret.
3. For live mode, turn on Financial Connections in the Stripe dashboard (Settings, Financial Connections). Test mode works without it, with Stripe's test banks.

Then press **Link a bank**. The accounts you pick belong to one Stripe customer that stands for the business, made on the first link.

**What it costs.** Stripe charges per linked account once, per account each month for daily transaction refreshes, and per balance refresh. Tradehall asks for a fresh balance at most once a day, so one account comes to a few dollars a month. See Stripe's pricing page for current rates.

**Syncing.** Once linked, Stripe refreshes transactions about once a day. `backoffice:bank-sync` runs hourly at :35 and reads only what Stripe found since the last sync, plus the account's balance, your Stripe balance, and your latest payouts. **Sync now** runs it at once. The first sync reads up to 180 days of history, as far as the bank allows.

**Sorting charges.** Every charge (money out) is filed as one of:

- **Business**, optionally under a cost line. A charge whose description names a running cost's vendor (its account name, or a distinctive word of the cost's name) and whose amount is within 10%, or a dollar, of that cost is filed this way on its own.
- **Personal**, for a shared account such as a personal card the business pays from for now.
- **Ignored**, for transfers between your own accounts, refunds, and the like.

Anything else waits under **To review**. The sidebar's Back office entry shows how many wait, and the dashboard shows a count. Pick several and decide them at once, or use **Always personal** on a row. To decide future transactions the same way, tick **Decide future transactions containing** and edit the text: rules apply to new transactions on each sync, and to those still waiting when you save one. Removing a rule leaves what it decided as it is.

Money in (deposits, payouts) is listed under **Money in** and never waits for review.

**Budget against the bank.** Once a bank is linked, the budget page shows the cash balance of active checking and savings accounts, your Stripe balance, and a chart of the last six months: what running costs were due each month against what was spent on charges marked business, with spending that has no cost line and charges still waiting shown on hover and in the table.

**Disconnecting** stops Stripe reading the account. Its transactions stay, so past months keep their actuals.

## Renewal reminders

`backoffice:remind` runs daily at 07:25. A yearly or one-time cost that is running, proposed, or planned fires `backoffice.charge_coming` 30, 7, and 1 days before its next charge. Each reminder fires once; changing the date starts them over. Once a running yearly cost's renewal date has passed, it moves to the same date next year. Reminders also wake agents through signals, and automations can act on them, such as by emailing you.

## Permissions

| Permission | Allows |
| --- | --- |
| `backoffice.budget.view` | Seeing the budget, costs, accounts, bank transactions, and the dashboard widget |
| `backoffice.budget.manage` | Adding, changing, importing, and removing them, linking and syncing banks, sorting charges, and Settings > Back office |

Neither belongs to a client, so neither can be limited to assigned clients. Give them to the owner, or a bookkeeper role.

## Automations, agents, and MCP

Catalog events: `backoffice.cost_added`, `backoffice.charge_coming`, `backoffice.bank_charges_to_review` (a sync found new charges nothing explains). Signal: `backoffice.charge_coming`.

| Tool | Does |
| --- | --- |
| `backoffice_summary` | Monthly costs, revenue, net, goal progress, categories, charges in the next 60 days, and a forecast when asked |
| `backoffice_list_costs` | Costs, filtered by status, category, account, type, or charges within a number of days |
| `backoffice_get_cost` | One cost with its notes |
| `backoffice_create_cost` | Adds a cost |
| `backoffice_update_cost` | Changes a cost, such as setting it to cut |
| `backoffice_import_costs` | Imports CSV text, with the same rules as the page |
| `backoffice_list_accounts` | Accounts with what their running costs come to a month |
| `backoffice_get_account` | One account with its notes and costs |
| `backoffice_create_account` | Adds an account |
| `backoffice_update_account` | Changes an account |
| `backoffice_list_bank_accounts` | Linked accounts with balances and sync status, and the Stripe balance and payouts |
| `backoffice_list_bank_transactions` | Transactions to review, or business, personal, ignored, money in, or all, by account, month, or text |
| `backoffice_review_bank_transactions` | Marks transactions business (under a cost or not), personal, or ignored, and can save a rule |
| `backoffice_sync_bank` | Syncs linked accounts now |
| `backoffice_list_bank_rules` | Rules that decide new transactions |
| `backoffice_delete_bank_rule` | Removes a rule |

`backoffice_summary` also returns the bank side once a bank is linked: cash balance, budget against actual spending for six months, and charges waiting. Linking a bank needs a person at the bank's sign-in, so it has no tool. Removing costs and accounts, and disconnecting a bank, stays with a person in the UI. Recurring revenue in `backoffice_summary` counts only the invoices and agreements the caller may see.
