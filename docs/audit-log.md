# Audit log

Tradehall keeps a log of sensitive changes: who made each one, how, when, and from which address. Use it to answer "who changed that?" months later, or to check what an agent or an MCP client like Claude did on someone's behalf.

## What it records

- **Settings.** Every change saved on a settings page, named by the page, such as "Changed Settings > Email". Connecting and disconnecting an integration says which one.
- **People and roles.** Staff and portal logins added, renamed, moved to another role or client, deactivated, reactivated, sent a password link, or with two-factor turned off. Roles created, deleted, or changed, with the permissions granted, taken away, or narrowed, and whether a role requires two-factor. Changes to which clients a staff member is assigned to.
- **Portal views.** Starting a view as a client contact, switching to acting as them, and ending it. What was changed while acting is on Settings > Portal views.
- **Clients.** Archiving and restoring a client.
- **Invoices and contracts.** Invoices issued and voided, payments recorded by hand, and contracts sent or withdrawn.
- **Agents.** Each time a person approves or declines an action an agent asked to take.
- **AI tools.** Every tool that changes something, run by an MCP client, an agent, or an automation, with the arguments it was given. A change that writes its own line, such as voiding an invoice, names the tool on that line instead of adding a second one. Tools that were refused for lack of permission are logged too. Tools that only read aren't.

Each line says how the change was made: **Web**, **MCP client**, **Agent**, **Automation**, or **Automatic** for scheduled work such as a recurring invoice, and the address of the person's browser or MCP client.

The log never holds secrets. Any value whose name looks like a password, token, key, code, or credential is replaced with `[redacted]`, settings pages are logged by name without their values, and long text is cut short.

## Reading it

Settings, Audit log lists the log, newest first. Filter it by kind of change, how it was made, who made it, client, and time, or search the summaries. Open a line to see its details. The permission is `system.audit`, which the owner role holds.

The `audit_list` tool gives MCP clients and agents holding the same permission the same log, with the same filters.

## How long it's kept

Entries are kept for a year unless you choose otherwise under **Keep entries** on the same page: 90 or 180 days, 1, 2, or 5 years, or forever. Older entries are deleted each night by the `audit:prune` task. Changing the period is itself logged, and it can only be changed on the page, not by a tool, since the log records what tools do.

## For module authors

Record a sensitive change with `audit.Record` from `tradehall/core/audit`, from the module's domain function so every path writes it. See [Writing a Tradehall module](modules.md#audit-log).
