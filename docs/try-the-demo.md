# Try the demo

The public demo at [demo.tradehall.hudsonvilledigital.com](https://demo.tradehall.hudsonvilledigital.com) is a full Tradehall with sample clients, tickets, invoices, proposals, contracts, and projects. There's nothing to install and no sign-up.

## Signing in

The login page has a button for each demo account, so you don't need to type anything:

| Account | Email | What you see |
| --- | --- | --- |
| Owner | `owner@tradehall.test` | Everything, including settings |
| Technician | `tech@tradehall.test` | The staff app with a technician's permissions |
| Client contact | `client@tradehall.test` | The client portal, as a client sees it |

The password for all three is `password`. Sign in as the owner to look around the staff side, then as the client to see the same records from the portal.

## Before you start

- **It's shared.** Other visitors use the same accounts and see what you add, so don't enter anything private.
- **It starts over every hour.** The data goes back to the sample set on the hour, and everyone is signed out. The banner at the top of each page shows when the next reset is.
- **Email is never sent.** Invoices, ticket replies, and proposals still "send", and you can read each one as the client would have received it under **Settings > Sent email** (sign in as the owner).
- **Some things are switched off.** File uploads, AI agents, online payments, and settings that connect to other services (email delivery, file storage, backups, updates, Cloudflare, MCP) don't work in the demo. Passwords, profiles, and users can't be changed.

## Trying everything

To try uploads, Stripe, agents, and MCP with your own accounts, run Tradehall yourself. [Running it locally](running-locally.md) takes one Docker command and loads the same sample data, and [Deploying](deploying.md) puts it on a server.

To run a demo like this one for your own business, see [Running a public demo](demo.md).
