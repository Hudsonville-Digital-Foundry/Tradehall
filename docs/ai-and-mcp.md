# AI agents and MCP

Tradehall works with Claude in two ways. MCP lets Claude, or any other MCP client, work in Tradehall as you. Agents are Claude-powered staff members that Tradehall runs itself.

## Connecting Claude with MCP

Tradehall serves an MCP server at `/mcp`. A connected client works as a staff member, with that person's permissions, so it can only see and change what they can.

- **Claude and other OAuth clients.** Open Settings, AI connections, copy the MCP address, and add it in Claude as a custom connector. Claude registers itself and shows Tradehall's consent screen. MCP clients need to reach the server, so for claude.ai the app has to be on a public HTTPS address.
- **Claude Code and clients that take a header.** Make a personal token under AI connections, then:

```shell
claude mcp add --transport http tradehall https://your-host/mcp --header "Authorization: Bearer <token>"
```

Every module adds its own tools, so a client can work with tickets, clients, invoices, projects, and the rest without extra setup. Anything staff do day to day has a tool: adding clients and sub-brands, managing contacts and their portal access, triaging texts, running projects and milestones, recurring invoices, quotes, contracts, proposals, leads, agreements, and Tech Checkups from start to proposal. A tool only runs for someone whose role allows the same thing in the UI. Deleting records, approving agents' actions, and operating the server stay in the UI on purpose. AI connections lists every connected app and token, and disconnects any of them.

Tools that email, text, or invoice a client say so, and ask Claude to check with you before running them.

Each staff member's connected clients share a limit of 120 requests a minute and 2,000 an hour (a batch counts once); past it, `/mcp` answers 429 with `Retry-After`. Ten wrong tokens a minute from one address are refused the same way, and OAuth sign-ups and token exchanges are limited per address too.

A tool can also hand the model a picture or PDF to look at, such as `support_get_attachment` with a client's screenshot. MCP clients get it as an image or embedded resource next to the JSON result, and agents get it as an image or document block in the tool result; the run page notes how many files the agent saw instead of showing them. A module returns `tools.WithFiles{Result: ..., Files: ...}` from its tool for this.

### Importing past invoices

`invoicing_import_invoice` records invoices another system already sent, such as PayPal's, with their original numbers, dates, and status. It emails nobody, creates nothing in Stripe, and runs no automations. A number already on record is refused, so running an import again doesn't duplicate anything.

## Agents

Agents run on the Claude API with the same tools. Connect Claude under **Settings > Integrations** with an API key from the Claude Console to turn them on, or set `ANTHROPIC_API_KEY`, which wins over the card ([Integrations](integrations.md)). Each agent has:

- **Instructions** that say what it does and how.
- **A personality**: a name, a tone (Friendly, Professional, Casual, or Direct), how much it says (Brief, Balanced, or Thorough), an optional sign-off for replies to clients, and a few words on anything else about how it talks. These go into its prompt for every run and chat. Its instructions win where they say otherwise, and it says it's an AI assistant if anyone asks.
- **Tools** it may use, picked from the same list MCP clients see.
- **Triggers**: by hand, a signal such as a client opening a ticket, a public intake address for a website form, or a daily time.

The new agent page starts from a preset (or blank), then asks for its name and personality. Its job, instructions, triggers, and tools come filled in from the preset, with the full trigger and tool lists folded away until you open them. Role, model, effort, clients, and the Active switch sit under **Advanced**, whose summary line shows the current choices. Agent setup stays in the UI on purpose, so there are no tools for it.

An agent works as its own staff account, so its role caps what it can do. Staff can also work with agents in [chat](chat.md) threads. Tools that change things can wait for a person to approve them, and the dashboard counts actions waiting for approval.

The Clients panel on an agent's form assigns it to clients, the same assignment the client page's Assigned staff panel makes, and decides whether it works for **Any client its role allows** or **Only the clients it's assigned to**. Kept to its clients (and their sub-brands), the agent's tools can't find or change another client's records, even when its role covers every client. Permissions that belong to no client, such as agreement plans or the forms themselves, still follow the role alone. See [Assigned staff](clients-and-contacts.md).

Presets cover support triage (reads a new ticket and the client's history, sets priority, leaves an internal note, and drafts a reply; friendly and balanced), website intake (professional and brief), and a back-office assistant (direct and brief). Agent runs go through the queue, so keep a worker running.

### Daily runs

Under **Choose when it starts**, an agent can run every day at a set time with its own task, such as "Write a morning digest of overdue invoices, renewals in the next 14 days, and tickets waiting on us." `agents:daily` checks every five minutes, so the run starts within five minutes of its time, once a day. The run's summary is emailed to everyone who may set up agents, with a link to the run. An agent that's paused or over its budget skips the day.

### Claude spend and budgets

Every call Tradehall makes to Claude is priced from Anthropic's list prices and kept: agent runs, chat replies, and AI features that aren't agents, such as the phone attendant and text screening. The Agents page shows this month's spend by agent and feature against the monthly budget, and `agents_usage` gives Claude and agents the same figures. These are estimates; the Claude Console has the actual bill.

- **Monthly budget**, on the Agents page, covers all of it. At 80% the people who may set up agents get an email. At 100% they get another, and AI pauses until the 1st of the month: signals start no runs, runs stop before their next call, and quick questions fail the way they do when Claude isn't connected (the phone attendant rings you when forwarding is on and otherwise takes a message, and texts from unknown numbers wait on the Texts page unscreened). Empty means no limit.
- **An agent's own budget**, under Advanced on its form, pauses only that agent once it has spent that much in the month.

Only a person can change either budget, so an agent can't raise its own limit. Quick questions with no model of their own, such as text screening, use Claude Haiku 5.5, the cheapest model; triage and digests usually do well on it too.

The demo seed adds a support triage agent and a website intake agent (intake address `/intake/demo-intake`) under a "Support agent" role.
