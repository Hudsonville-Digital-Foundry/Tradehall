import { Link } from '@inertiajs/react';
import { ExternalLink, Eye, Pencil, RefreshCw } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ListState } from '@/types';

import { CertificateCell, hostLabel, StatusBadge, uptimeLabel, type WebsiteRow } from './shared';

interface Props {
    websites: WebsiteRow[];
    list: ListState;
    can_manage: boolean;
}

export default function WebsitesIndex({ websites, list, can_manage }: Props) {
    const columns: Column<WebsiteRow>[] = [
        {
            key: 'name',
            header: 'Website',
            sort: 'name',
            cell: (website) => (
                <div>
                    <Link
                        href={`/websites/${website.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {website.name}
                    </Link>
                    <div className="text-xs break-all text-muted-foreground">{website.url}</div>
                    {hostLabel(website) && <div className="text-xs text-muted-foreground">{hostLabel(website)}</div>}
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (website) =>
                website.client && (
                    <Link href={`/clients/${website.client.id}`} className="hover:underline">
                        {website.client.name}
                    </Link>
                ),
        },
        {
            key: 'status',
            header: 'Status',
            sort: 'status',
            cell: (website) => (
                <div>
                    <StatusBadge status={website.status} />
                    {website.status === 'down' && website.last_error && (
                        <div className="mt-1 text-xs text-destructive">{website.last_error}</div>
                    )}
                </div>
            ),
        },
        {
            key: 'uptime',
            header: 'Uptime, 30 days',
            hideOnPhones: true,
            cell: (website) => uptimeLabel(website.uptime_30d),
        },
        {
            key: 'cert',
            header: 'Certificate',
            sort: 'cert',
            hideOnPhones: true,
            cell: (website) => <CertificateCell website={website} />,
        },
    ];

    return (
        <AppLayout title="Websites">
            <PageHeader
                title="Websites"
                description="Client sites, where they're hosted, and whether they're up. Each monitored site is checked every five minutes."
                actions={can_manage && <ButtonLink href="/websites/create">New website</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={websites}
                columns={columns}
                rowKey={(website) => website.id}
                empty="No websites yet. Add a client site to start checking it."
                rowActions={(website) => [
                    { label: 'Open', icon: Eye, href: `/websites/${website.id}` },
                    { label: 'Visit the site', icon: ExternalLink, href: website.url, newTab: true },
                    can_manage && { label: 'Edit', icon: Pencil, href: `/websites/${website.id}/edit` },
                    can_manage &&
                        website.status !== 'paused' && {
                            label: 'Check now',
                            icon: RefreshCw,
                            method: 'post',
                            href: `/websites/${website.id}/checks`,
                        },
                ]}
            />
        </AppLayout>
    );
}
