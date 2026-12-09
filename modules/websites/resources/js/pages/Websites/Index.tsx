import { Link, router } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { CertificateCell, hostLabel, StatusBadge, uptimeLabel, type WebsiteRow } from './shared';

interface Props {
    websites: WebsiteRow[];
    status: string;
    counts: Record<string, number>;
    can_manage: boolean;
}

export default function WebsitesIndex({ websites, status, counts, can_manage }: Props) {
    const tabs = [
        { value: 'all', label: 'All' },
        { value: 'down', label: 'Down' },
        { value: 'up', label: 'Up' },
        { value: 'unknown', label: 'Not checked' },
        { value: 'paused', label: 'Checks off' },
    ];

    return (
        <AppLayout title="Websites">
            <PageHeader
                title="Websites"
                description="Client sites, where they're hosted, and whether they're up. Each monitored site is checked every five minutes."
                actions={can_manage && <ButtonLink href="/websites/create">New website</ButtonLink>}
            />
            <div className="mb-4 flex flex-wrap gap-2" role="tablist" aria-label="Status">
                {tabs.map((tab) => (
                    <button
                        key={tab.value}
                        type="button"
                        role="tab"
                        aria-selected={status === tab.value}
                        onClick={() => router.get('/websites', { status: tab.value }, { preserveState: true })}
                        className={`rounded-full border px-3 py-1 text-sm ${
                            status === tab.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'border-border bg-card text-foreground hover:bg-accent'
                        }`}
                    >
                        {tab.label}
                        <span className="ml-1.5 opacity-70">{counts[tab.value] ?? 0}</span>
                    </button>
                ))}
            </div>
            <Panel>
                <Table
                    headers={['Website', 'Status', 'Uptime, 30 days', 'Certificate']}
                    hideOnPhones={[3, 4]}
                    empty={
                        status === 'all'
                            ? 'No websites yet. Add a client site to start checking it.'
                            : 'No websites here.'
                    }
                >
                    {websites.map((website) => (
                        <tr key={website.id}>
                            <Cell>
                                <Link
                                    href={`/websites/${website.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {website.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">
                                    {website.client?.name} · {website.url}
                                </div>
                                {hostLabel(website) && (
                                    <div className="text-xs text-muted-foreground">{hostLabel(website)}</div>
                                )}
                            </Cell>
                            <Cell>
                                <StatusBadge status={website.status} />
                                {website.status === 'down' && website.last_error && (
                                    <div className="mt-1 text-xs text-destructive">{website.last_error}</div>
                                )}
                            </Cell>
                            <Cell>{uptimeLabel(website.uptime_30d)}</Cell>
                            <Cell>
                                <CertificateCell website={website} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
