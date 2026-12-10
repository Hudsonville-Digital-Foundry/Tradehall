import { Link, router, usePage } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import Markdown from '@/components/Markdown';
import { Button, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';

import WebsitePanels, { type WebsitePanel } from './Panels';
import { hostLabel, StatusBadge, uptimeLabel, type WebsiteRow } from './shared';

interface Outage {
    id: number;
    started_at: string;
    ended_at: string | null;
    reason: string;
}

interface Props {
    website: WebsiteRow & {
        repository_url: string | null;
        admin_url: string | null;
        expected_text: string | null;
        notes: string | null;
        notes_html: string;
    };
    outages: Outage[];
    can_manage: boolean;
    custom_fields: CustomFieldPanel;
    panels: WebsitePanel[];
}

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm break-words text-foreground">{children}</dd>
        </div>
    );
}

function ExternalLink({ href }: { href: string }) {
    return (
        <a href={href} target="_blank" rel="noreferrer" className="text-primary hover:underline">
            {href}
        </a>
    );
}

function lasted(outage: Outage): string {
    const end = outage.ended_at ? new Date(outage.ended_at) : new Date();
    const minutes = Math.round((end.getTime() - new Date(outage.started_at).getTime()) / 60000);
    const text = minutes < 120 ? `${minutes} min` : `${(minutes / 60).toFixed(1)} h`;

    return outage.ended_at ? text : `${text} so far`;
}

export default function WebsiteShow({ website, outages, can_manage, custom_fields, panels }: Props) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const remove = () => {
        if (confirm(`Remove ${website.name}? Its checks and outage history go too.`)) {
            router.delete(`/websites/${website.id}`);
        }
    };

    return (
        <AppLayout title={website.name}>
            <PageHeader
                title={website.name}
                description={
                    <>
                        <Link href={`/clients/${website.client_id}`} className="text-primary hover:underline">
                            {website.client?.name}
                        </Link>{' '}
                        · <StatusBadge status={website.status} />
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            {website.monitored && (
                                <Button variant="outline" onClick={() => router.post(`/websites/${website.id}/checks`)}>
                                    Check now
                                </Button>
                            )}
                            <ButtonLink variant="outline" href={`/website-changes/create?website=${website.id}`}>
                                Request a change
                            </ButtonLink>
                            <ButtonLink variant="outline" href={`/websites/${website.id}/edit`}>
                                Edit
                            </ButtonLink>
                            <Button variant="ghost" onClick={remove}>
                                Remove
                            </Button>
                        </>
                    )
                }
            />
            {errors.check && <p className="mb-4 text-sm text-destructive">{errors.check}</p>}
            <div className="grid gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Panel title="Status">
                        <dl className="grid gap-4 sm:grid-cols-3">
                            <Detail label="Uptime, 30 days">{uptimeLabel(website.uptime_30d)}</Detail>
                            <Detail label="Last check">
                                {website.last_checked_at ? formatDateTime(website.last_checked_at) : 'Not yet'}
                            </Detail>
                            <Detail label="Response">
                                {website.last_status_code ? `HTTP ${website.last_status_code}` : '–'}
                                {website.last_response_ms !== null && ` in ${website.last_response_ms} ms`}
                            </Detail>
                        </dl>
                        {website.last_error && (
                            <p className="mt-4 text-sm text-destructive">
                                {website.status === 'down' && website.down_since
                                    ? `Down since ${formatDateTime(website.down_since)}. `
                                    : 'Last check failed. '}
                                {website.last_error}
                            </p>
                        )}
                        {!website.monitored && (
                            <p className="mt-4 text-sm text-muted-foreground">Checks are off for this website.</p>
                        )}
                    </Panel>
                    <Panel title="Certificate">
                        {website.cert_expires_at ? (
                            <dl className="grid gap-4 sm:grid-cols-3">
                                <Detail label="Expires">
                                    {formatDate(website.cert_expires_at)}
                                    {website.cert_days_left !== null &&
                                        (website.cert_days_left < 0
                                            ? ' (expired)'
                                            : ` (${website.cert_days_left} days)`)}
                                </Detail>
                                <Detail label="Issued by">{website.cert_issuer ?? '–'}</Detail>
                                <Detail label="Verifies">
                                    {website.cert_error ? (
                                        <span className="text-destructive">{website.cert_error}</span>
                                    ) : (
                                        'Yes'
                                    )}
                                </Detail>
                            </dl>
                        ) : (
                            <p className="text-sm text-muted-foreground">
                                {website.url.startsWith('https://')
                                    ? 'Read on the next check.'
                                    : 'This address uses plain HTTP, so there is no certificate to read.'}
                            </p>
                        )}
                    </Panel>
                    <WebsitePanels panels={panels} />
                    <Panel title="Outages">
                        <Table headers={['Started', 'Lasted', 'Why']} hideOnPhones={[3]} empty="No outages recorded.">
                            {outages.map((outage) => (
                                <tr key={outage.id}>
                                    <Cell>{formatDateTime(outage.started_at)}</Cell>
                                    <Cell>{lasted(outage)}</Cell>
                                    <Cell>{outage.reason}</Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-3">
                            <Detail label="Address">
                                <ExternalLink href={website.url} />
                            </Detail>
                            {hostLabel(website) && <Detail label="Runs on">{hostLabel(website)}</Detail>}
                            {website.admin_url && (
                                <Detail label="Admin">
                                    <ExternalLink href={website.admin_url} />
                                </Detail>
                            )}
                            {website.repository_url && (
                                <Detail label="Repository">
                                    <ExternalLink href={website.repository_url} />
                                </Detail>
                            )}
                            {website.expected_text && (
                                <Detail label="Page must contain">{website.expected_text}</Detail>
                            )}
                            <Detail label="Client portal">{website.portal_visible ? 'Shown' : 'Hidden'}</Detail>
                        </dl>
                        {website.notes && (
                            <div className="mt-4 border-t pt-4">
                                <Markdown html={website.notes_html} />
                            </div>
                        )}
                    </Panel>
                    <CustomFieldsPanel panel={custom_fields} />
                </div>
            </div>
        </AppLayout>
    );
}
