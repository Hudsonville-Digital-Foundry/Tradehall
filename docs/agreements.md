# Agreements

The agreements module holds the monthly plans you sell and the clients on them. A plan is priced flat, per user, or per device, and can include support hours each month. Each client's agreement bills once a month on one invoice: the plan, any add-ons, the support time you logged, and a credit for the hours the plan includes.

## Plans

Add the plans you sell under Settings > Agreement plans. A plan has a name, what it covers, its pricing, a price, and the support hours it includes each month. For example:

| Plan | Pricing | Price | Hours included |
| --- | --- | --- | --- |
| Essentials | Per user | $65 | 1 |
| Complete | Per user | $95 | 3 |
| Website care | Flat | $150 | 1 |

A client's agreement copies the plan's terms when it starts, so changing a plan later never changes an agreement already running. Uncheck **Offer it for new agreements** to retire a plan without touching the clients on it.

## Starting an agreement

Choose New agreement on the Agreements page, on a client's Agreement tab, or next to a plan in Settings. Pick the client and a plan, then change anything for this client:

- **Users or devices**: how many the price is multiplied by. A flat plan has none.
- **Support hours included each month.**
- **Add-ons**: fixed monthly charges on the same invoice, such as backup storage or software seats.
- **Starts**: the first month bills on this day, and each month after on the same day of the month. An agreement that starts on the 31st bills on the last day of shorter months.
- **Ends**: leave empty to run month to month.

## How a month bills

Every day at 06:30 UTC, `agreements:bill` bills each agreement whose next month starts that day, catching up on any days the scheduler missed. Each bill makes one invoice, issued on the first day of the month it covers, with:

1. The plan for the month ahead, such as "Essentials, January 2027 (per user)", at the user or device count.
2. Each add-on.
3. Every unbilled item for the client, including each time entry from [Timesheets](projects-and-time.md) at your hourly rate.
4. A credit for the support hours the plan includes, up to the hours logged, such as "Support hours included in Essentials (2 of 2 hours)".

So the plan is billed in advance, and support time is billed after the work: hours past what the plan includes are the overage, at your hourly rate. If Stripe is connected, the invoice goes to Stripe like any other. See [Invoices and payments](invoices-and-payments.md).

Billing sweeps up all of the client's unbilled work, so let the agreement bill it. Invoice the Unbilled work on a client's Invoices tab by hand only when you mean to bill hours at full rate before the month ends.

An agreement's page shows this month's hours against what's included, and every month it billed with its invoice. The dashboard shows what agreements bring in each month and which clients are past their included hours.

## Changing and ending

Edit an agreement to change its count, price, hours, add-ons, or end date. Changes apply from the next month billed; months already billed stay as they were. Once an agreement has billed, its start date stays put. Agents and MCP clients can change the user or device count with `agreements_set_quantity`.

Choose **End agreement** and pick the last day it covers. No month that starts after that day is billed. Time logged after the last bill stays unbilled for you to invoice.

## In the portal

Client contacts see **Your plan** in the portal: what their plan covers, what it costs each month, the support time used this month against what's included, and the next invoice date. Staff notes stay private.

## Permissions

| Permission | Allows |
| --- | --- |
| `agreements.agreements.view` | Seeing agreements, their billing, and the dashboard figures |
| `agreements.agreements.manage` | Starting, changing, and ending agreements, and editing plans |

## Automations, agents, and MCP

Automations can run when an agreement starts (`agreements.agreement_started`), changes (`agreements.agreement_changed`, with the old terms in `before`), is given an end date (`agreements.agreement_ended`), or bills a month (`agreements.agreement_billed`). Agents and MCP clients get `agreements_list`, `agreements_get`, `agreements_list_plans`, and `agreements_set_quantity`, checked against the same permissions as the pages.
