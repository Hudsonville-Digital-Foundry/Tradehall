# Assets

The Assets module keeps your clients' equipment and the sites it lives at: what each thing is, its serial number, who uses it, and when it was bought and its warranty ends. Enter assets by hand or import a spreadsheet. Tradehall reminds you before warranties end, and clients see their equipment in the portal.

Assets never hold passwords or other credentials. Keep those in your password manager.

## Sites

A site is one of a client's locations, such as an office, a shop, or a home office. Add, rename, and remove sites from the **Sites** panel on the client's **Assets** tab. Each site has a name, an address, and staff notes (where the network closet is, who has keys). Removing a site keeps its assets, without a site.

## Assets

Add an asset from Assets in the sidebar, a client's Assets tab, or Ctrl+K. Each asset has:

- **Name**, such as a hostname or "Front desk PC", and **kind**: workstation, laptop, server, network, printer, phone, tablet, camera, or other.
- **Site**, one of the client's sites, or none.
- **Manufacturer**, **model**, and **serial** (or service tag).
- **Assigned to**: a person, or a role like "Front desk".
- **Purchased on** and **warranty ends on**.
- **IP address** and **notes**, for staff only. Notes render as Markdown.
- **Status**: in use, spare, or retired. Retired assets drop out of the portal, the dashboard, and reminders, and are hidden from the list until you tick "Show retired".
- Whether it shows in the client's portal.

Moving an asset to another client clears its site, since sites belong to one client.

## Importing a spreadsheet

**Import** on the Assets page or a client's tab takes a CSV file, or rows pasted in. The first row names the columns. Only **Name** is required. Tradehall also reads Type, Status, Site, Manufacturer, Model, Serial, Assigned to, Purchased, Warranty ends, IP address, and Notes, and common names for them, such as Device name, Location, Make, Service tag, User, or Warranty expires, so most exports from spreadsheets and other tools import as they are.

- **Kinds** are read from the Type column, so "Desktop" becomes a workstation and "Switch" or "Access point" becomes network gear. Anything else is "other".
- **Dates** can be written as 2027-03-31, 3/31/2027, or Mar 31, 2027.
- **Matching.** A row whose serial matches one of the client's assets (ignoring case) updates it, and fills only the columns the row has, so a sheet with just Serial and Assigned to updates who uses what. Other rows add assets.
- **Sites** are matched by name and added when new.
- **All or nothing.** If any row is wrong, such as a missing name or a date Tradehall can't read, nothing is imported and every problem is listed by row number.

One import takes up to 2,000 rows.

## Warranty reminders

`assets:remind` runs daily at 07:20. An asset in use or kept as a spare fires `assets.warranty_ending` 30 and 7 days before its warranty ends, and once when it has ended. Each reminder fires once; changing the date starts them over. A warranty that had already ended more than a week before Tradehall first saw it sends nothing, so importing old equipment doesn't flood you. Reminders also wake agents through signals, and automations can act on them.

The dashboard counts the assets under management and lists warranties ending in the next 30 days.

## In the portal

Contacts whose client has equipment to show get an **Equipment** page, grouped by site, with each asset's kind, make and model, serial, who uses it, and when its warranty ends. Retired assets, hidden assets, IP addresses, and notes stay private. The portal permission key is `assets.portal.assets`.

## Permissions

| Permission | Allows |
| --- | --- |
| `assets.assets.view` | Seeing sites and assets, the client tab, and the dashboard widget |
| `assets.assets.manage` | Adding, changing, importing, and removing sites and assets |

Both can be limited to assigned clients.

## Automations, agents, and MCP

Catalog events: `assets.asset_added`, `assets.warranty_ending`. Signal: `assets.warranty_ending`.

| Tool | Does |
| --- | --- |
| `assets_list` | Assets, filtered by client, site, kind, status, text, or warranties ending within a number of days |
| `assets_get` | One asset with its notes |
| `assets_create` | Adds an asset |
| `assets_update` | Changes an asset, retires it, or moves it to another client |
| `assets_import` | Imports CSV text for a client, with the same rules as the page |
| `assets_list_sites` | A client's sites with their asset counts |
| `assets_create_site` | Adds a site |
| `assets_update_site` | Renames a site or changes its address or notes |

Removing sites and assets stays with a person in the UI.
