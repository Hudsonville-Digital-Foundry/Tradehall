# Booking

The booking module gives you a public page where people pick a time for a Tech Checkup, or anything else you offer, without a back-and-forth over email. Each booking files itself under a lead, so the sales pipeline stays current on its own.

## Turning it on

Booking is off on a new install. Open Settings > Booking and:

1. Check **Let people book**. The page lives at `/book` on your Tradehall address, such as `https://portal.example.com/book`. Link to it from your website.
2. Pick your **time zone**. Your hours, the times people see, and the times in emails are all in it.
3. Set your **hours** for each day of the week. Bookings start and end inside them.
4. Set the **gap between bookings** (for travel), the **notice needed** before a booking, and how far ahead people **can book**. The defaults are 30 minutes, 24 hours, and 30 days.
5. Add an address under **Copy each booking to** if you want an email for every booking, move, and cancellation.

## Services

A new install has one service, Tech Checkup, two hours long. Add others under Services, each with its own length, description, and page at `/book/<name>`. When only one service can be booked, `/book` goes straight to it. Uncheck **People can book it** to hide a service without deleting it.

Open times come in half-hour steps. A time is offered only when the whole service, plus the gap on either side, is free.

## What happens when someone books

The person picks a day and a time, then fills in their name, business, email, phone, and anything you should know. Then:

- **They get an email** with the time, a calendar invite (`invite.ics`) that adds it to Google Calendar, Outlook, or Apple Calendar, and a link to move or cancel it themselves.
- **It's filed under a lead.** If an open lead already has their email, the booking goes on that lead, and a New lead moves to Checkup booked. Otherwise Tradehall adds a lead from the website at Checkup booked. Either way, the booking, any move, and any cancellation land on the lead's history. See [Leads](leads.md).
- **You see it** under Sales > Bookings, on the dashboard under Coming up, and in your calendar feed.
- **They get a reminder** about a day before, unless they booked less than a day ahead.

The booking page has a hidden field that only bots fill in, and it takes at most five bookings an hour from one address.

## Moving and cancelling

The link in every email lets the person pick a new time or cancel, up until the booking starts. Staff with the permission to manage bookings can cancel from Bookings; the person gets an email saying so. Either way the time opens up again.

## Calendar feed

Settings > Booking shows a private calendar address. Subscribe to it in Google Calendar (Other calendars, From URL), Apple Calendar, or Outlook to see every booking there; calendar apps check it every few hours. Anyone with the address can read your bookings, so keep it to yourself. Check **Make a new address when I save** to replace it if it gets out.

## Your own calendars

The Calendars tab of Settings > Booking keeps the booking page off times you're already busy, such as a dentist appointment on your personal Google Calendar or meetings on a work Outlook calendar. Connect as many as you like; each one is someone's, and every connected calendar's busy times block the booking page, with your gap between bookings either side.

Each calendar connects by its secret iCal address, so there's no sign-in or Google Cloud app to set up:

- **Google Calendar.** On a computer, open Settings, pick the calendar under Settings for my calendars, and copy **Secret address in iCal format**. A Google Workspace admin can turn this off.
- **Outlook or Microsoft 365.** In Outlook on the web, open Settings › Calendar › Shared calendars, publish the calendar with **Can view when I'm busy**, and copy the ICS link. Some work accounts don't allow publishing.
- **Apple iCloud.** Share the calendar as a public calendar and copy its webcal:// link.

Tradehall reads the calendar when you connect it, so a wrong address says so at once, then again every 15 minutes (`booking:sync-calendars`), or when you choose **Read now**. It keeps busy times for the next six months. Repeating events, moved occurrences, and Outlook's time zone names are understood. Events marked free (Google's all-day events are, by default) and cancelled events don't block time, and neither do Tradehall's own bookings if you connect the booking feed. If a read fails, the calendar shows the error and its last busy times keep counting until a read works again.

The address is a secret: anyone with it can read that calendar. Tradehall encrypts it with `APP_KEY` (moved by `secrets:reencrypt`), never shows it again, and only reads `https://` addresses on the internet. If you reset the address in Google, connect the calendar again with the new one.

Settings > Integrations has a Calendars card that shows what's connected and tests every calendar.

## Blocked dates

Under **Blocked dates** on Settings > Booking, block whole days nobody can book, such as holidays or a vacation, each with an optional note. **Add US holidays** fills in the usual ones for the next twelve months (New Year's Day, Memorial Day, Independence Day, Labor Day, Thanksgiving and the day after, Christmas Eve, Christmas, and New Year's Eve); remove any you work. Save to apply. Days are in the booking time zone, and bookings already on a day you block stay.

## Permissions

| Permission | Allows |
| --- | --- |
| `booking.appointments.view` | Seeing bookings and the dashboard list |
| `booking.appointments.manage` | Cancelling bookings, Settings > Booking, and Settings > Booking > Calendars |

## Automations, agents, and MCP

Automations can run when someone books (`booking.appointment_booked`), moves a booking (`booking.appointment_moved`), or cancels (`booking.appointment_cancelled`). Agents can start on the `booking.appointment_booked` signal, for example to research the business before the visit. Agents and MCP clients get `booking_list`, `booking_list_open_times`, and `booking_cancel`, plus `booking_list_calendars`, `booking_add_calendar`, `booking_sync_calendars`, `booking_block_dates`, and `booking_unblock_dates`, checked against the same permissions as the pages. Disconnecting a calendar stays on the settings page.
