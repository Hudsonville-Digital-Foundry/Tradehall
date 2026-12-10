# Support tickets

Tickets are conversations between a client and your staff about one request. Clients open them from Support in the portal or by email, and staff open them for a client from Tickets (`G T`) or a client's Tickets tab.

## Opening a ticket

- **Clients** choose Support, New request in the portal, with a subject, details, how urgent it is, and up to 5 attachments of 10 MB each.
- **Staff** choose New ticket (`N T`) to log a request that came in by phone or in person. Pick the client and priority. The client gets the first message by email, the same as a staff reply, so they can answer it.
- **Email** opens a ticket when email-to-ticket is set up (see [Email-to-ticket](email-to-ticket.md)).
- **Text messages** open a ticket when a client contact texts your Twilio number (see [Text messages](text-messages.md)).
- **Phone calls** open a ticket when the virtual attendant takes a client's request (see [Phone calls](phone-calls.md)).
- **Agents and MCP clients** use `support_open_ticket`.

## Statuses

| Status | Shown to staff as | Means |
| --- | --- | --- |
| `open` | Waiting on us | The client wrote last |
| `waiting` | Waiting on client | Staff replied and the client owes an answer |
| `closed` | Closed | Done |

Replies move a ticket between the first two on their own: a staff reply makes it waiting on the client, and a client reply opens it again. Staff change the status, priority (low, normal, high, urgent), and assignee from the ticket's sidebar. Tickets can only be assigned to staff.

## Replies and internal notes

Staff replies go out on the ticket's channel, email or text. A ticket keeps the channel it came in on, a portal or staff ticket starts on the contact's choice, and staff or the client can switch it on the ticket (see [Text messages](text-messages.md#replies)). Emailed replies go to the client's contacts, each with their own reply address when email-to-ticket is on. Tick "Internal note" to leave a note only staff see: it never reaches the portal or the client's email, and it doesn't change the status.

Client activity on an assigned ticket is emailed to the assignee. Activity on an unassigned ticket goes to `SUPPORT_NOTIFY_ADDRESS`, or nowhere when it's empty.

## Attachments

Replies show their pictures (JPEG, PNG, GIF, and WebP) as thumbnails and other files as chips with their size. Click a thumbnail or a PDF to preview it full screen; the arrow keys step through every picture and PDF on the ticket, and Escape closes the preview. The preview has buttons to open the file in a new tab or download it. Any other file downloads when clicked. Clients see the same previews in the portal, except for files on internal notes.

Thumbnails are made the first time someone views them and kept next to the original as `<file>.thumb.jpg` on the uploads disk, turned upright for photos a phone took sideways. A picture over 40 megapixels shows as it is instead. Previews are served with the type read from the file itself, never its name, so an HTML file renamed to `.png` only downloads.

## Custom fields

Owners can add fields to tickets under Settings, Custom fields. They show on the ticket, as filters and columns on the ticket list, and in the portal when a field is marked visible to clients (see [Custom fields](custom-fields.md)).

## For agents and automations

MCP clients and agents can list, read, open, reply to, and update tickets. `support_get_ticket` lists each reply's attachments, and `support_get_attachment` hands one to the model: pictures (shrunk to 1568 pixels on the long side) and PDFs to look at, and text files such as logs or CSVs as text. The "Support triage" agent preset reads new tickets and drafts replies for approval (see [AI agents and MCP](ai-and-mcp.md)). Agents can be set to act when a client opens a ticket or replies. Automations can run on these events (see [Automations](automations.md)):

| Event | When |
| --- | --- |
| `support.ticket_opened` | Anyone opened a ticket. `author.staff` is false when a client did |
| `support.ticket_replied` | Someone replied where both sides can see it. Internal notes don't count |
| `support.ticket_updated` | Staff or an agent changed the status, priority, or assignee. `changes` holds each change with `from` and `to` |

## Permissions

| Permission | Lets a person |
| --- | --- |
| `support.tickets.view` | See tickets and a client's Tickets tab |
| `support.tickets.manage` | Open, reply to, and update tickets, and say who sent texts from unknown numbers |
| `support.texts.manage` | Connect Twilio under Settings > Integrations (with `system.integrations`) |
