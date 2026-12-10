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

## Renewal reminders

`backoffice:remind` runs daily at 07:25. A yearly or one-time cost that is running, proposed, or planned fires `backoffice.charge_coming` 30, 7, and 1 days before its next charge. Each reminder fires once; changing the date starts them over. Once a running yearly cost's renewal date has passed, it moves to the same date next year. Reminders also wake agents through signals, and automations can act on them, such as by emailing you.

## Permissions

| Permission | Allows |
| --- | --- |
| `backoffice.budget.view` | Seeing the budget, costs, accounts, and the dashboard widget |
| `backoffice.budget.manage` | Adding, changing, importing, and removing them, and Settings > Back office |

Neither belongs to a client, so neither can be limited to assigned clients. Give them to the owner, or a bookkeeper role.

## Automations, agents, and MCP

Catalog events: `backoffice.cost_added`, `backoffice.charge_coming`. Signal: `backoffice.charge_coming`.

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

Removing costs and accounts stays with a person in the UI. Recurring revenue in `backoffice_summary` counts only the invoices and agreements the caller may see.
