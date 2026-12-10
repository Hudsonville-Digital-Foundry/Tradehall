import { Link } from '@inertiajs/react';
import { ExternalLink, Eye } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';
import type { ListState } from '@/types';

import { ChangeBadge, type ChangeRow, hours } from './shared';

interface Props {
    changes: ChangeRow[];
    list: ListState;
    can_manage: boolean;
}

function billingLabel(change: ChangeRow): string {
    if (change.billing === 'hours') {
        return change.estimate_hours ? `Plan hours, about ${hours(change.estimate_hours)}` : 'Plan hours';
    }

    return change.billing === 'quote' ? 'Quoted' : 'Not decided';
}

export default function ChangesIndex({ changes, list, can_manage }: Props) {
    const columns: Column<ChangeRow>[] = [
        {
            key: 'title',
            header: 'Change',
            sort: 'title',
            cell: (change) => (
                <div>
                    <Link
                        href={`/website-changes/${change.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {change.title}
                    </Link>
                    {change.website && <div className="text-xs text-muted-foreground">{change.website.name}</div>}
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (change) =>
                change.client && (
                    <Link href={`/clients/${change.client.id}`} className="hover:underline">
                        {change.client.name}
                    </Link>
                ),
        },
        {
            key: 'status',
            header: 'Status',
            sort: 'status',
            cell: (change) => <ChangeBadge status={change.status} />,
        },
        {
            key: 'billing',
            header: 'Billing',
            hideOnPhones: true,
            cell: (change) => (
                <div>
                    <div>{billingLabel(change)}</div>
                    {Number(change.hours_logged) > 0 && (
                        <div className="text-xs text-muted-foreground">{hours(change.hours_logged)} logged</div>
                    )}
                </div>
            ),
        },
        {
            key: 'updated',
            header: 'Last activity',
            sort: 'updated',
            hideOnPhones: true,
            cell: (change) => <span className="text-muted-foreground">{formatDateTime(change.updated_at)}</span>,
        },
    ];

    return (
        <AppLayout title="Website changes">
            <PageHeader
                title="Website changes"
                description="Changes clients ask for on their sites. Small ones use their plan hours, bigger ones get a quote, and nothing goes live until the client approves a preview."
                actions={can_manage && <ButtonLink href="/website-changes/create">New request</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={changes}
                columns={columns}
                rowKey={(change) => change.id}
                empty="No change requests here. Clients ask for changes from the portal."
                rowActions={(change) => [
                    { label: 'Open', icon: Eye, href: `/website-changes/${change.id}` },
                    change.preview_url && {
                        label: 'Open the preview',
                        icon: ExternalLink,
                        href: change.preview_url,
                        newTab: true,
                    },
                ]}
            />
        </AppLayout>
    );
}
