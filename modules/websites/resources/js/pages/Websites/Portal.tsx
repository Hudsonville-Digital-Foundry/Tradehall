import { Link } from '@inertiajs/react';

import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';

import WebsitePanels, { type WebsitePanel } from './Panels';
import { type Status, StatusBadge, uptimeLabel } from './shared';

interface PortalWebsite {
    id: number;
    name: string;
    url: string;
    status: Status;
    last_checked_at: string | null;
    down_since: string | null;
    uptime_30d: number | null;
    cert_expires_at: string | null;
    custom_fields: CustomFieldPanel;
    panels: WebsitePanel[];
}

export default function PortalWebsites({
    websites,
    can_ask_changes,
}: {
    websites: PortalWebsite[];
    can_ask_changes: boolean;
}) {
    return (
        <AppLayout title="Websites">
            <PageHeader
                title="Websites"
                description="The websites we look after for you. We check each one every few minutes and hear about it as soon as one goes down."
            />
            {websites.length === 0 ? (
                <Panel>
                    <p className="py-6 text-center text-sm text-muted-foreground">No websites to show yet.</p>
                </Panel>
            ) : (
                <div className="grid gap-6 md:grid-cols-2">
                    {websites.map((website) => (
                        <Panel key={website.id} title={website.name} actions={<StatusBadge status={website.status} />}>
                            <dl className="space-y-3 text-sm">
                                <div>
                                    <dt className="text-xs text-muted-foreground">Address</dt>
                                    <dd>
                                        <a
                                            href={website.url}
                                            target="_blank"
                                            rel="noreferrer"
                                            className="text-primary hover:underline"
                                        >
                                            {website.url}
                                        </a>
                                    </dd>
                                </div>
                                <div>
                                    <dt className="text-xs text-muted-foreground">Uptime, last 30 days</dt>
                                    <dd className="text-foreground">{uptimeLabel(website.uptime_30d)}</dd>
                                </div>
                                {website.status === 'down' && website.down_since && (
                                    <div>
                                        <dt className="text-xs text-muted-foreground">Down since</dt>
                                        <dd className="text-destructive">
                                            {formatDateTime(website.down_since)}. We're on it.
                                        </dd>
                                    </div>
                                )}
                                {website.cert_expires_at && (
                                    <div>
                                        <dt className="text-xs text-muted-foreground">
                                            Security certificate renews by
                                        </dt>
                                        <dd className="text-foreground">{formatDate(website.cert_expires_at)}</dd>
                                    </div>
                                )}
                                {website.last_checked_at && (
                                    <p className="text-xs text-muted-foreground">
                                        Last checked {formatDateTime(website.last_checked_at)}
                                    </p>
                                )}
                            </dl>
                            <PortalCustomFields panel={website.custom_fields} />
                            {can_ask_changes && (
                                <Link
                                    href={`/portal/website-changes?website=${website.id}`}
                                    className="mt-4 inline-block text-sm text-primary hover:underline"
                                >
                                    Ask for a change to this site
                                </Link>
                            )}
                            <WebsitePanels panels={website.panels} />
                        </Panel>
                    ))}
                </div>
            )}
        </AppLayout>
    );
}
