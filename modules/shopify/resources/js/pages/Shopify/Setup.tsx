export interface Setup {
    app_url: string;
    callback_url: string;
    scopes: string;
    api_version: string;
}

/** The steps that make a custom app in the Shopify Dev Dashboard reach this Tradehall. */
export function SetupSteps({ setup }: { setup: Setup }) {
    return (
        <ol className="list-decimal space-y-1.5 pl-5 text-sm text-muted-foreground">
            <li>
                In your{' '}
                <a
                    href="https://dev.shopify.com/dashboard"
                    target="_blank"
                    rel="noreferrer"
                    className="text-primary hover:underline"
                >
                    Shopify Dev Dashboard
                </a>
                , create an app for this store. Give it the <code className="text-foreground">{setup.scopes}</code>{' '}
                scope, the App URL <code className="break-all text-foreground">{setup.app_url}</code>, and the
                redirection URL <code className="break-all text-foreground">{setup.callback_url}</code>. Turn off
                embedding in the Shopify admin.
            </li>
            <li>
                Add your Tradehall server's IP address to the app's IP allowlist. Shopify requires one for a store
                outside your organization.
            </li>
            <li>
                Under Settings &gt; Access requests, open Protected customer data access and request name, email, phone,
                and address. Shopify&apos;s sales report requires it even though Tradehall only reads totals, and custom
                apps get it right away.
            </li>
            <li>
                Under Distribution, choose Custom distribution, enter the store's myshopify.com domain, and send the
                install link to the store owner, or install it yourself if your collaborator access allows.
            </li>
            <li>Copy the app's client ID and secret into the form here, then choose Connect on the store's page.</li>
        </ol>
    );
}
