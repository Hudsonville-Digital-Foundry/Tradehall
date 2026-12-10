# Client reports

The Client reports module writes each client a monthly report from the work Tradehall already knows about: support tickets, website uptime, Microsoft 365 and Google Workspace licenses, equipment, and hours. Reports are drafted for you to review, add a note to, and send. Sent reports go to the client by email and stay in their portal.

## How a month goes

1. **Drafts.** `reports:generate` runs at 06:30 on the first of each month. It drafts last month's report for every client that had something to report and doesn't have one yet. A client with nothing in any section gets no report.
2. **Review.** The dashboard lists drafts waiting to be sent. Open one to see exactly what the client will see. Write a note for the top in Markdown, such as a summary of the month and what's next. **Refresh figures** rebuilds the sections from current data and keeps your note.
3. **Send.** **Send to client** emails the client's portal contacts (or its primary contact, or the client's own address), with a sentence from each section and a link to the report in their portal. A sent report can't change.

You can also generate a report any time from Reports or a client's **Reports** tab, for one client or for every client you look after. Generating never sends anything.

Turn on **Send reports without review** under Options to have each new report emailed as soon as it's drafted on the first of the month. It's off by default.

## Sections

Each module adds its own section. A section is left out when it has nothing for that client and month.

| Section | Shows |
| --- | --- |
| Support | Requests that came in, requests resolved (by when they were last closed), requests still open, and the ones resolved |
| Websites | Uptime over the month and outages, for each monitored website shown in the portal |
| Microsoft 365 | Licenses and seats in use as they stand now, unused seats, and, for tenants synced from Microsoft, licensed people without multi-factor sign-in |
| Google Workspace | Licenses and seats in use as they stand now, unused seats, and, for synced accounts, licensed people without 2-Step Verification |
| Equipment | Devices under care now, how many were added in the month, and warranties ending in the three months after it |
| Hours | Time logged for the client in the month and what it went to |

Only records the client could see in the portal count, such as websites and tenants marked as visible and assets that aren't hidden or retired. Under Options, untick a section to leave it out of every report, for example Hours for clients on a flat rate.

Figures are saved when a report is generated, so the client reads what you reviewed even if records change afterward.

### Adding a section from a module

A module adds a section by implementing `reports.SectionProvider`:

```go
func (*MyModule) ReportSections() []reports.Section {
	return []reports.Section{{Key: "mymodule.things", Title: "Things", Order: 60, Load: thingsReport}}
}
```

`Load` gets the client ID and the `reports.Period` and returns a `*reports.SectionData` (a summary sentence, figures, and rows) or nil to leave the section out. Everything it returns goes to the client, so return only what the client may see. A section that fails is logged and left out, so one module can't stop a report.

## In the portal

Contacts get a **Reports** page listing sent reports, newest first. Drafts never show. The portal permission key is `reports.portal.reports`.

## Permissions

| Permission | Allows |
| --- | --- |
| `reports.reports.view` | Seeing reports and the client tab |
| `reports.reports.manage` | Generating, writing notes, sending, removing, and changing options |

Both can be limited to assigned clients. Generating for every client only covers the clients the person looks after.

## Automations, agents, and MCP

Catalog events: `reports.report_ready`, `reports.report_sent`.

| Tool | Does |
| --- | --- |
| `reports_list` | Reports, filtered by client, month, or status |
| `reports_get` | One report with its note and sections as the client will see them |
| `reports_generate` | Drafts or refreshes a month's report for one client, or for every client you look after |
| `reports_update` | Writes a draft's note |
| `reports_send` | Emails a draft to the client and opens it in their portal |
| `reports_set_options` | Turns sending without review on or off, or leaves sections out |

Removing a report stays with a person in the UI.
