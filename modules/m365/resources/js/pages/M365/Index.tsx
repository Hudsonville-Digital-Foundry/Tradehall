import { Link } from '@inertiajs/react';
import { Eye, Pencil, RefreshCw } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ListState } from '@/types';

import { AccessCell, type TenantRow } from './shared';

export default function M365Index({
    tenants,
    list,
    can_manage,
}: {
    tenants: TenantRow[];
    list: ListState;
    can_manage: boolean;
}) {
    const columns: Column<TenantRow>[] = [
        {
            key: 'name',
            header: 'Tenant',
            sort: 'name',
            cell: (tenant) => (
                <div>
                    <Link
                        href={`/m365/${tenant.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {tenant.name}
                    </Link>
                    <div className="text-xs text-muted-foreground">{tenant.domain}</div>
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (tenant) =>
                tenant.client && (
                    <Link href={`/clients/${tenant.client.id}`} className="hover:underline">
                        {tenant.client.name}
                    </Link>
                ),
        },
        {
            key: 'seats',
            header: 'Seats',
            align: 'right',
            cell: (tenant) => (
                <div>
                    {tenant.seats}
                    {tenant.billing_mismatches > 0 && (
                        <div className="text-xs text-destructive">
                            {tenant.billing_mismatches === 1
                                ? "1 doesn't match its agreement"
                                : `${tenant.billing_mismatches} don't match`}
                        </div>
                    )}
                </div>
            ),
        },
        { key: 'unused', header: 'Unused', align: 'right', hideOnPhones: true, cell: (tenant) => tenant.unused },
        {
            key: 'access',
            header: 'Admin access',
            sort: 'gdap',
            hideOnPhones: true,
            cell: (tenant) => <AccessCell tenant={tenant} />,
        },
    ];

    return (
        <AppLayout title="Microsoft 365">
            <PageHeader
                title="Microsoft 365"
                description="Client tenants, how you reach them, and the licenses they pay for."
                actions={can_manage && <ButtonLink href="/m365/create">New tenant</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={tenants}
                columns={columns}
                rowKey={(tenant) => tenant.id}
                empty="No tenants yet. Add a client's Microsoft 365 tenant and its licenses."
                rowActions={(tenant) => [
                    { label: 'Open', icon: Eye, href: `/m365/${tenant.id}` },
                    can_manage && { label: 'Edit', icon: Pencil, href: `/m365/${tenant.id}/edit` },
                    can_manage &&
                        tenant.graph_consented_at && {
                            label: 'Sync from Microsoft',
                            icon: RefreshCw,
                            method: 'post',
                            href: `/m365/${tenant.id}/syncs`,
                        },
                ]}
            />
        </AppLayout>
    );
}
