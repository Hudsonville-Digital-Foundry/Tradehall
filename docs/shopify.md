# Shopify

The Shopify module reads the sales of the Shopify stores you look after for clients, and bills a monthly share of a store's gross profit when the client pays you one. The figures come from each store's own analytics through ShopifyQL, so they match what the store owner sees in Shopify.

## Why each store gets its own app

A Shopify Partner or collaborator login lets you work in a store's admin, but it gives no API access to the store's orders or sales. The Partner API only covers your own Partner account: app and theme earnings. So Tradehall reads each store through a custom app made for it in your Shopify Dev Dashboard and installed on the store from a custom distribution link. Since January 2026, stores can no longer create apps in their own admin, so this is also how Shopify expects agencies to do it.

A custom distribution app installs on one store, or on several stores in one Shopify Plus organization, so make one app per client store.

## Setting up a store

1. In the [Shopify Dev Dashboard](https://dev.shopify.com/dashboard), create an app for the store. Give it:
   - the `read_reports` scope, which ShopifyQL needs;
   - your Tradehall address followed by `/shopify/launch` as the App URL, and followed by `/shopify/callback` as an allowed redirection URL;
   - embedding in the Shopify admin turned off;
   - your Tradehall server's IP address on its IP allowlist. Shopify requires an allowlist for a custom app installed on a store outside your organization;
   - protected customer data access: under **Settings > Access requests**, open **Protected customer data access**, choose **Manage**, select name, email, phone, and address, and request access. ShopifyQL refuses to run without this Level 2 access, even though Tradehall only reads daily totals and never a customer's details. Custom apps get it right away, without a review.
2. Under **Distribution**, choose **Custom distribution**, enter the store's `myshopify.com` domain, and send the install link to the store owner, or install it yourself if your collaborator access allows it.
3. In Tradehall, open **Shopify** in the sidebar and choose **New store**. Pick the client and the website the store runs, and paste the app's client ID and secret. The secret is encrypted and never shown again.
4. On the store's page, choose **Connect** and approve the app in Shopify. When the store owner installs the app from the install link instead, Shopify sends them through the same steps, and they see a page saying the store is connected; they don't need a Tradehall login.

Tradehall asks Shopify for an expiring token and refreshes it as it goes. Once connected, it reads the store's sales back to the start of its revenue share (at least 90 days), then the last three days every night at 03:50.

If a read fails with "Access denied for shopifyqlQuery field", the app is missing protected customer data access: request it as above, then choose **Read sales now** on the store's page. If it still fails, choose **Connect** again.

## What the figures mean

- **Net sales** are gross sales less discounts and returns. They leave out tax, shipping, duties, and fees.
- **Gross profit** is the net sales of items that have a **cost per item** in Shopify, less that cost.
- **Sales without a cost** are net sales of items with no cost per item. Shopify leaves them out of gross profit entirely, so a store missing costs looks less profitable than it is. Tradehall warns about them on the store's page and the website's page. Fill in each product's cost in Shopify, or check that your inventory or POS sync sends it, to count them.

Every sales channel that runs through Shopify counts: the online store, marketplaces such as eBay connected through Shopify, and the rest. A store that also sells in person through Shopify POS can leave POS sales out.

Returns count on the day they happen, the way Shopify's own reports count them, so a return in December lowers December's figures, not the month of the sale.

## Revenue share

On a store, set **Share of gross profit**, such as 2%, and the day it **counts from**. On the 2nd of each month, Tradehall reads last month's sales again and saves last month's share as a draft for review. The sidebar shows how many are waiting. You can also work out any month from the store's page.

Each share freezes the month's figures: orders, net sales, sales without a cost, cost, gross profit, the percent, and the amount. A month with no profit, or a loss, bills nothing.

- **Approve** adds the share as one line to the client's next invoice, through billing intake like logged hours, so a client with an agreement sees it on the agreement's monthly invoice. The line shows how it was worked out, such as "Revenue share, November 2026: 2% of 550.00 gross profit on 1500.00 net sales (tcb.myshopify.com)".
- **Skip** leaves the month unbilled, with an optional note.

A share is billed only under a signed contract. Draft the agreement in Contracts for the same client, send it, and pick it as the store's **Contract** once it's linked. Until that contract is signed, Approve is turned off and the store's page says why. Drafts are still worked out each month, so nothing is lost while the contract is pending.

A draft can be worked out again until it's decided. Approved and skipped months stay as they are.

The website's page shows the store's last 30 days and its latest shares. Clients see the same panel in their portal, with only approved shares.

## Permissions

- **See Shopify stores and their sales** (`shopify.stores.view`)
- **Add, connect, change, and remove Shopify stores** (`shopify.stores.manage`)
- **Work out and approve Shopify revenue shares** (`shopify.shares.approve`)

Each can be limited to assigned clients on the Roles page.

## AI tools

Claude and agents can use `shopify_list`, `shopify_get`, `shopify_get_sales`, `shopify_create`, `shopify_update`, `shopify_sync`, `shopify_list_shares`, `shopify_calculate_share`, `shopify_approve_share`, and `shopify_skip_share`. Approving a share bills the client, so the tool asks the model to confirm the month and amount first. Connecting a store's app and removing a store stay in the UI.
