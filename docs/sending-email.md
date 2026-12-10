# Sending email

Tradehall emails invoices, ticket replies, sign-in links, invitations, and alerts. It can send through:

- **An SMTP server.** Any provider or mail server works: SendGrid, Postmark, Mailgun, Amazon SES, Microsoft 365, Google Workspace, or your own.
- **SendGrid's API.** Use it on hosts that block outgoing SMTP ports, such as DigitalOcean and some Railway and Render plans.
- **Resend or Amazon SES's API**, which Laravel for Go has built in. These are set in the environment only.
- **The log.** Emails are written to Tradehall's log and never sent. A new install starts here.

Whichever you pick, your provider has to allow the sender address. That usually means verifying its domain with SPF and DKIM records.

## In Settings > Email

To send through SendGrid's API, connect it under **Settings > Integrations** ([Integrations](integrations.md)): paste the API key, and Tradehall checks it, switches email to SendGrid, and turns on [delivery events](#delivery-events).

For SMTP, open **Settings > Email**, pick SMTP, fill it in, and press **Send a test email**. The test goes to your own address and uses what's on the page, so you can try settings before you save them. Saving signs in to the server first, and saves nothing if that fails. The password is stored encrypted with `APP_KEY`.

The **Sender** is the From address and name on every email. Saved here, it replaces `MAIL_FROM_ADDRESS` and `MAIL_FROM_NAME`.

Only roles with the **Set up how Tradehall sends email** permission see the page. Whoever has the mail server login can send as your business, so grant it only to owners.

## In the environment

Set `MAIL_MAILER` to choose a mailer in the environment. The environment then wins: the settings page shows what it uses and can only send a test. When `MAIL_MAILER` is empty or `log`, the settings page decides.

| Variable | Example | Notes |
| --- | --- | --- |
| `MAIL_MAILER` | `smtp` | `smtp`, `sendgrid`, `resend`, `ses`, or `failover`. Empty or `log` lets the settings page choose |
| `MAIL_FROM_ADDRESS` | `hello@example.com` | The sender |
| `MAIL_FROM_NAME` | `Acme IT` | Defaults to `APP_NAME` |
| `MAIL_SMTP_HOST` | `smtp.sendgrid.net` | Required for `smtp` |
| `MAIL_SMTP_PORT` | `587` | Defaults to 465 with `tls` and 587 otherwise |
| `MAIL_SMTP_USERNAME` | `apikey` | Leave empty if the server doesn't ask for a login |
| `MAIL_SMTP_PASSWORD` | | |
| `MAIL_SMTP_ENCRYPTION` | `starttls` | `tls` (TLS from the start, port 465), `starttls` (required upgrade, port 587), or `none`. Empty uses TLS on 465, and STARTTLS elsewhere when the server offers it |
| `SENDGRID_API_KEY` | `SG.…` | Required for `sendgrid`. The key needs the Mail Send permission |
| `RESEND_API_KEY` | `re_…` | Required for `resend` |
| `SENDGRID_WEBHOOK_PUBLIC_KEY` | `MFkw…` | The verification key of SendGrid's signed event webhook. See [Delivery events](#delivery-events) |

Tradehall never sends a password over a connection that isn't encrypted, except to a server on the same machine. With `none`, leave the username empty, or use `localhost`.

## SendGrid

1. In SendGrid, verify your domain under **Settings > Sender Authentication** and add the DNS records it gives you.
2. Create an API key under **Settings > API Keys** with **Restricted Access** and **Mail Send** turned on.
3. Use SMTP with host `smtp.sendgrid.net`, port `587`, username `apikey` (the literal word), and the API key as the password:

```shell
MAIL_MAILER=smtp
MAIL_SMTP_HOST=smtp.sendgrid.net
MAIL_SMTP_PORT=587
MAIL_SMTP_USERNAME=apikey
MAIL_SMTP_PASSWORD=SG.your-key
MAIL_FROM_ADDRESS=hello@yourdomain.com
```

If your host blocks port 587, try port `2525`. If it blocks that too, use the API instead: `MAIL_MAILER=sendgrid` and `SENDGRID_API_KEY=SG.your-key`.

## Other providers

| Provider | Host | Port | Username | Password |
| --- | --- | --- | --- | --- |
| Postmark | `smtp.postmarkapp.com` | 587 | Server API token | The same token |
| Mailgun | `smtp.mailgun.org` (`smtp.eu.mailgun.org` in the EU) | 587 | `postmaster@your-domain` | Its SMTP password |
| Amazon SES | `email-smtp.<region>.amazonaws.com` | 587 | SMTP username | SMTP password (not your AWS keys) |
| Microsoft 365 | `smtp.office365.com` | 587 | The mailbox address | Its password; the mailbox needs SMTP AUTH turned on |
| Google Workspace | `smtp.gmail.com` | 587 | The mailbox address | An app password |
| Your own relay | Its address | 25 | Empty | Empty, with encryption `none` |

## Delivery events

SendGrid can tell Tradehall what became of each email, and each contact card on a client's page then shows it: a bounced address or an unsubscribe as a red badge, a delayed or blocked email as a yellow one, and the last delivery date otherwise. Texts work the same way through Twilio (see [Text messages](text-messages.md)).

Connecting SendGrid under **Settings > Integrations** turns them on: Tradehall adds a signed event webhook in SendGrid that posts to `https://your-tradehall/email/sendgrid/events` with Delivered, Deferred, Bounced, Dropped, Spam Reports, Unsubscribes, Group Unsubscribes and Resubscribes, Opened, and Clicked, and saves its verification key. The API key needs Mail Settings > Event Webhook access for this; with Mail Send alone, email still goes through SendGrid and the card says events couldn't be turned on.

When SendGrid is set in the environment, add the webhook in SendGrid yourself, turn on Signed Event Webhook, and set its verification key in `SENDGRID_WEBHOOK_PUBLIC_KEY`.

Tradehall answers the webhook only once a key is set, and refuses any post the key doesn't verify. A hard bounce, a spam report, or an unsubscribe marks the address as not taking email; a group resubscribe turns it back on. SendGrid itself stops sending to those addresses, so the badge explains why a client didn't get an invoice. Events arriving out of order don't replace a newer one.

## Open and click tracking

Invoices (and their reminders), quotes, proposals, contracts, and emailed ticket replies show an **Emails** list on their page: who each email went to, when, and whether SendGrid delivered it. With open and click tracking on, it also shows when each email was first opened and clicked, with the count and last link on hover. Ticket replies show the same under each staff reply. The record tools (`invoicing_get_invoice`, `invoicing_list_quotes`, `proposals_get`, `contracts_get`, and `support_get_ticket`) return it too, so Claude can answer "has the client opened the invoice yet?".

Turn it on under **Settings > Email > Open and click tracking**, or with the `email_set_tracking` tool (`email_get_tracking` reads it). Both start off. Tracking needs email sent through SendGrid, either its API (connected under Settings > Integrations) or SMTP through `smtp.sendgrid.net`, and [delivery events](#delivery-events) on. With any other mailer the section says what's missing, and record pages still list when each email went out.

- **Opens** come from a tiny image SendGrid adds to the email. Apple Mail loads every email's images for privacy, whether or not anyone reads it; SendGrid flags those opens and Tradehall labels them "Opened by Apple Mail, maybe not read". Gmail loads images through its own proxy and caches them, so it usually reports only the first open. Treat opens as estimates.
- **Clicks** send links through SendGrid first. Some mail filters, such as Microsoft Defender, click links to check them, so a click within seconds of delivery may be a machine.
- Emails that hold a sign-in link (password resets, email checks, invitations) are never tracked, and Tradehall turns SendGrid's click tracking off for them, whatever the SendGrid account's own setting, so their links are never rewritten.

Tradehall tells SendGrid, email by email, whether to track it: over the API in `tracking_settings`, and over SMTP in the `X-SMTPAPI` header. Each tracked email carries custom args (`th_record`, `th_record_id`, `th_message`) that SendGrid hands back on every event. Turning tracking on also sets the webhook that Settings > Integrations made to post Opened and Clicked events. When you set the webhook up yourself (`SENDGRID_WEBHOOK_PUBLIC_KEY`), tick **Opened** and **Clicked** in SendGrid's event webhook settings.

The record's list is kept for as long as the record, unlike Sent email, which keeps 30 days.

## Sent email

**Settings > Sent email** lists every email Tradehall sent, logged, or couldn't send in the last 30 days, newest first, with a search by subject or recipient and a filter by status. Open one to see who it went to, when, through which mailer, its attachments by name, and the error if it failed, with a preview of the email as the client saw it and its plain-text version.

- **Sent** means the mail server or SendGrid accepted it. Whether it then reached the inbox is up to them.
- **Logged** means the log mailer wrote it down and nothing was sent.
- **Failed** shows the server's answer. A queued email that's retried and then goes through changes to Sent.

Emails that hold a sign-in link (password resets, email checks, and invitations) keep their subject and recipients but not what they said, so nobody who can read the list can use the link. The preview runs the email's HTML in a sandbox with scripts turned off. Attachments themselves aren't kept.

It shows email sent through Settings > Email, `smtp`, `sendgrid`, and the log. Email sent through `resend`, `ses`, or `failover` in the environment isn't listed. The page needs the same permission as Settings > Email, since emails can hold anything Tradehall sends a client. Emails older than 30 days are deleted every night at 04:30 UTC by `mail:prune-sent`.

## When email doesn't arrive

Start with **Settings > Sent email**: a failed email shows why. Queued email is sent by the queue worker, so check that it's running. The **Monitoring** page lists jobs that failed. A server that refuses an email with a 5xx code, such as a wrong password or an unverified sender, fails the job straight away, because retrying won't help. Anything else, such as a dropped connection, is retried.
