# Viewing the portal as a contact

Staff can see the portal exactly as one of a client's contacts sees it, to check an invoice, a ticket, or a project before answering them. Every view is logged.

## Starting a view

On a client's page, each contact with a portal login has a **View as** button. Give a short reason and confirm your own password, and the portal opens as that contact. A bar across the top of every page says whose portal you're seeing and how long is left. **Return to your account** takes you back to the client's page without signing in again.

A view lasts at most an hour, then ends by itself. Signing out during a view ends the view instead, and leaves the contact signed in on their own devices.

Only client contacts can be viewed as, never staff or AI agents' accounts. A contact whose role requires two-factor can still be viewed as, since you passed your own two-factor when you signed in.

## Viewing and acting

A view starts read-only: nothing can be saved, and the portal says so if you try.

Staff whose role also holds `users.impersonate.write` see **Act as them** on the bar. It asks for a reason, then lets you reply to tickets, open tickets, comment on projects, and fill in forms as the contact. Even then, these stay off, because they belong to the contact alone:

- Paying an invoice, saving a card, or turning on autopay.
- Signing or declining a contract, and accepting or declining a proposal or quote.
- The contact's settings: profile, password, two-factor, shortcuts, and AI connections.

Each change made while acting is logged with its time and address.

## The log

Settings, Portal views lists every view, newest first: who viewed as whom, for which client, the reason, whether and why they switched to acting, when and how it ended, and each change made. Starting and switching are also noted on the client's activity, which only staff see. The contact isn't emailed.

The `impersonations_list` tool gives MCP clients and agents the same log. A view can't be started from a tool.

## Permissions

| Permission | Allows |
| --- | --- |
| `users.impersonate` | Viewing the portal as a contact, read-only. The staff member also needs `clients.view`. |
| `users.impersonate.write` | Viewing, and switching to acting as the contact. |
| `users.manage` | Reading the log in Settings and through `impersonations_list`. |
